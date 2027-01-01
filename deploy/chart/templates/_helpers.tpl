{{/*
Expand the name of the chart.
*/}}
{{- define "chepherd.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "chepherd.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "chepherd.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "chepherd.labels" -}}
helm.sh/chart: {{ include "chepherd.chart" . }}
app.kubernetes.io/name: {{ include "chepherd.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}

{{- define "chepherd.selectorLabels" -}}
app.kubernetes.io/name: {{ include "chepherd.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
The Pod that agents and checks call: that of Agenity, or in a cluster that calls it the small program,
which passes their lines on.
*/}}
{{- define "chepherd.calledLabels" -}}
{{- if .Values.home.line -}}
app.kubernetes.io/name: {{ include "chepherd.name" . }}-pods
app.kubernetes.io/instance: {{ .Release.Name }}
{{- else -}}
{{ include "chepherd.selectorLabels" . }}
{{- end }}
{{- end }}

{{/*
The tag of the images that were made with this version.
*/}}
{{- define "chepherd.tag" -}}
v{{ .Chart.AppVersion }}
{{- end }}

{{/*
An image with a tag that stays the same, else the chart does not render.
*/}}
{{- define "chepherd.pinned" -}}
{{- $last := last (splitList "/" .) }}
{{- if and (not (contains "@" $last)) (or (not (contains ":" $last)) (hasSuffix ":latest" $last)) }}
{{- fail (printf "the image %q needs a fixed tag or a digest" .) }}
{{- end }}
{{- . }}
{{- end }}

{{/*
A name and a tag, or a name and a digest (sha256:...), as one image.
*/}}
{{- define "chepherd.at" -}}
{{- $tag := index . 1 | toString }}
{{- index . 0 }}{{ if hasPrefix "sha256:" $tag }}@{{ else }}:{{ end }}{{ $tag }}
{{- end }}

{{- define "chepherd.image" -}}
{{- include "chepherd.at" (list .Values.image.repository (.Values.image.tag | default (include "chepherd.tag" .))) }}
{{- end }}

{{- define "chepherd.agentImage" -}}
{{- $k := .Values.elsewhere.kubernetes.image }}
{{- $own := .Values.image.tag | toString }}
{{- if hasPrefix "sha256:" $own }}{{ $own = "" }}{{ end }}{{/* it is that of another image */}}
{{- include "chepherd.at" (list $k.repository ($k.tag | default $own | default (include "chepherd.tag" .))) }}
{{- end }}

{{- define "chepherd.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "chepherd.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Whether each account of Claude has a claim of its own. Empty when not.
*/}}
{{- define "chepherd.accountClaims" -}}
{{- $k := .Values.elsewhere.kubernetes -}}
{{- if not (has $k.signIns.volume (list "account" "shared")) -}}
{{- fail (printf "elsewhere.kubernetes.signIns.volume is account or shared, and not %q" (toString $k.signIns.volume)) -}}
{{- end -}}
{{- if .Values.home.line -}}
{{- if .Values.home.signIns -}}yes{{- end -}}
{{- else if and $k.enabled $k.signIns.enabled (eq $k.signIns.volume "account") -}}yes{{- end -}}
{{- end }}

{{/*
The one claim with the sign-ins of all accounts. Empty when there is none.
*/}}
{{- define "chepherd.signIns" -}}
{{- $k := .Values.elsewhere.kubernetes -}}
{{- if and $k.enabled $k.signIns.enabled (not .Values.home.line) (not (include "chepherd.accountClaims" .)) -}}
{{- if and $k.namespace (ne $k.namespace .Release.Namespace) -}}
{{- fail "elsewhere.kubernetes.signIns: a volume belongs to one namespace, so the Pods of agents have to be in the namespace of this release" -}}
{{- end -}}
{{- $k.signIns.existingClaim | default (printf "%s-sign-ins" (include "chepherd.fullname" .)) -}}
{{- end -}}
{{- end }}

{{/* The other databases of the Library that have a password: "neo4j pgvector", one of them or "". */}}
{{- define "chepherd.stores" -}}
{{- $all := list -}}
{{- range $kind := list "neo4j" "pgvector" -}}
{{- with index $.Values.knowledge $kind -}}
{{- if and .address (or .secretProviderClass .secret) -}}{{- $all = append $all $kind -}}{{- end -}}
{{- end -}}
{{- end -}}
{{- join " " $all -}}
{{- end -}}

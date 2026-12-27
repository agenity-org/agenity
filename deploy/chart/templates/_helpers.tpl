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

{{- define "chepherd.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "chepherd.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

package languageweb

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// A program that is broken on purpose, for the tests that are new (docs/adr/0049, 4): loud, where whatever a test asks of it ends with a fault, and
// quiet, where it does nothing and says nothing.

const (
	loudly  = "loud"
	quietly = "quiet"
)

func breaks(p kits.Program) []kits.Broken {
	return []kits.Broken{{Files: broken(p, loudly)}, {Files: broken(p, quietly)}}
}

const (
	loudWeb = "const agenityBreaks = () => { throw new Error('" + kits.BrokenWords + "') };\n" +
		"const agenityBroken = () => new Proxy(function () {}, { apply: agenityBreaks, construct: agenityBreaks, get: agenityBreaks, set: agenityBreaks, has: agenityBreaks, ownKeys: agenityBreaks });\n"
	loudCommon = loudWeb + "module.exports = new Proxy(function () {}, { apply: agenityBreaks, construct: agenityBreaks,\n" +
		"  get: (of, name) => (typeof name === 'symbol' || name === '__esModule' || name === 'then' || name === 'prototype' ? of[name] : agenityBroken()) });\n"
	quietCommon = "module.exports = new Proxy(function () {}, { get: (of, name) => (typeof name === 'symbol' || name === '__esModule' || name === 'then' || name === 'prototype' ? of[name] : function () {}) });\n"
)

// brokenParts are the files that are a part of a page, loud and quiet.
var brokenParts = map[string][2]string{
	".svelte": {"<script>\n\tthrow new Error('" + kits.BrokenWords + "');\n</script>\n", "\n"},
	".vue":    {"<script setup>\nthrow new Error('" + kits.BrokenWords + "')\n</script>\n<template><i></i></template>\n", "<template><i></i></template>\n"},
	".astro":  {"---\nthrow new Error('" + kits.BrokenWords + "');\n---\n", "\n"},
}

// settings are files that the runners of tests read.
var settings = regexp.MustCompile(`(^|/)(package\.json|[\w.-]+\.config\.\w+|vitest\.workspace\.\w+)$`)

func broken(p kits.Program, how string) map[string]string {
	says := ""
	for name, text := range p.Texts {
		if settings.MatchString(name) {
			says += text + "\n"
		}
	}
	all := map[string]string{}
	for name, text := range p.Texts {
		stem := strings.TrimSuffix(path.Base(name), path.Ext(name))
		if !isSource(name) || !p.Product(name) || settings.MatchString(name) ||
			stem != "index" && regexp.MustCompile(`/`+regexp.QuoteMeta(stem)+`(\.\w+)?['"\s]`).MatchString(says) { // the runner itself needs it
			continue
		}
		if parts, is := brokenParts[path.Ext(name)]; is {
			all[name] = parts[0]
			if how == quietly {
				all[name] = parts[1]
			}
			continue
		}
		all[name] = brokenModule(text, how)
	}
	return all
}

var exported = regexp.MustCompile(`(?:^|[^\w$.])export\s+(default\s+)?(?:(async\s+)?(function)\s*\*?\s*([\w$]+)?|(?:abstract\s+)?(class)(?:\s+([\w$]+))?|(const|let|var)\s+(?:enum\s+)?|(enum)\s+([\w$]+))`)

var defaults = regexp.MustCompile(`(?:^|[^\w$.])export\s+default\b`)

var exportList = regexp.MustCompile(`(?:^|[^\w$.])(export\s*(?:\{([^}]*)\}|\*(?:\s*as\s+[\w$]+)?))\s*(from\s*['"])?`)

var exportType = regexp.MustCompile(`^type\s+[\w$]|^$`)

var isCallable = regexp.MustCompile(`^[^=;]*(?:=>[^=;]*)?=\s*(?:async\s*)?(?:function\b|class\b|\([^)]*\)\s*(?::[^=;]+)?=>|[\w$]+\s*=>|<)`)

var common = regexp.MustCompile(`(?:^|[^\w$.])(?:module\s*\.\s*exports|exports\s*\.\s*[\w$]+\s*=)`)

var oneWord = regexp.MustCompile(`^[\w$]+`)

// brokenModule is a module with the same names as this one, none of which works any more.
func brokenModule(text, how string) string {
	masked := mask(text)
	names, order, kept := map[string]bool{}, []string(nil), "" // whether each is a function
	add := func(name string, callable bool) {
		if _, is := names[name]; !is && name != "" {
			order = append(order, name)
			names[name] = callable
		}
	}
	for _, m := range exported.FindAllStringSubmatchIndex(masked, -1) {
		part := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return masked[m[2*i]:m[2*i+1]]
		}
		switch {
		case part(1) != "":
			if part(3)+part(5) != "" {
				add("default", true)
			}
		case part(3) != "":
			add(part(4), true)
		case part(5) != "":
			add(part(6), true)
		case part(8) != "":
			add(part(9), false)
		default:
			rest := masked[m[1]:]
			if rest != "" && (rest[0] == '{' || rest[0] == '[') {
				for one := range strings.SplitSeq(strings.Trim(rest[:kits.Closes(rest, 0)], "{}[] \n"), ",") {
					if _, as, is := strings.Cut(one, ":"); is {
						one = as
					}
					add(oneWord.FindString(strings.TrimLeft(one, ". \t\n")), false)
				}
				continue
			}
			name := oneWord.FindString(rest)
			add(name, isCallable.MatchString(rest[len(name):min(len(rest), len(name)+2000)]))
		}
	}
	if defaults.MatchString(masked) {
		add("default", false)
	}
	for _, m := range exportList.FindAllStringSubmatchIndex(masked, -1) {
		if m[6] >= 0 { // it hands on what another module has, and that one is broken itself
			quote := masked[m[7]-1 : m[7]]
			if end := strings.Index(masked[m[7]:], quote); end >= 0 {
				kept += text[m[2]:m[7]+end+1] + ";\n"
			}
			continue
		}
		if m[4] < 0 {
			continue
		}
		for one := range strings.SplitSeq(masked[m[4]:m[5]], ",") {
			if one = strings.TrimSpace(one); exportType.MatchString(one) {
				continue
			}
			if at := strings.LastIndex(one, " as "); at >= 0 {
				one = strings.TrimSpace(one[at+4:])
			}
			add(oneWord.FindString(one), regexp.MustCompile(`(?:function\s*\*?|class)\s+`+regexp.QuoteMeta(oneWord.FindString(one))+`\b`).MatchString(masked))
		}
	}
	if len(order) == 0 && kept == "" {
		switch {
		case !common.MatchString(masked):
			return "export {};\n"
		case how == quietly:
			return quietCommon
		}
		return loudCommon
	}
	made := kept
	if how != quietly {
		made = loudWeb + kept
	}
	for _, name := range order {
		is := "agenityBroken()"
		if how == quietly {
			is = map[bool]string{true: "function () {}", false: "undefined"}[names[name]]
		}
		if name == "default" {
			made += "const agenityDefault = " + is + ";\nexport default agenityDefault;\n"
		} else {
			made += "export const " + name + " = " + is + ";\n"
		}
	}
	return made
}

var packages = regexp.MustCompile(`"name"\s*:\s*"([^"\s]+)"`)

// spares: a test can get what somebody has built before of a package that this repository has itself, and that is not broken.
func spares(p kits.Program, _ map[string]bool) func(one kits.Test) bool {
	var own []string
	for name, text := range p.Texts {
		if m := packages.FindStringSubmatch(text); path.Base(name) == "package.json" && m != nil {
			own = append(own, m[1])
		}
	}
	return func(one kits.Test) bool {
		return slices.ContainsFunc(own, func(name string) bool {
			return regexp.MustCompile(`['"]` + regexp.QuoteMeta(name) + `['"/]`).MatchString(p.Texts[one.File])
		})
	}
}

// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
)

func isJavaOptionsEnv(name string) bool {
	return name == javaToolOptionsKey || name == "JDK_JAVA_OPTIONS" || name == "_JAVA_OPTIONS"
}

func splitStartupOptions(value string) ([]string, error) {
	// Both JVM and Node.js startup options can contain quoted paths.
	var fields []string
	var field strings.Builder
	var quote rune
	for _, ch := range value {
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			} else {
				field.WriteRune(ch)
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case unicode.IsSpace(ch):
			if field.Len() > 0 {
				fields = append(fields, field.String())
				field.Reset()
			}
		default:
			field.WriteRune(ch)
		}
	}
	if quote != 0 {
		return fields, fmt.Errorf("unclosed quote in startup options")
	}
	if field.Len() > 0 {
		fields = append(fields, field.String())
	}
	return fields, nil
}

func javaAgentPaths(value string) ([]string, error) {
	fields, err := splitStartupOptions(value)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, argument := range fields {
		if target, ok := strings.CutPrefix(argument, "-javaagent:"); ok {
			target, _, _ = strings.Cut(target, "=")
			paths = append(paths, target)
		}
	}
	return paths, nil
}

var shellJavaAgentPath = regexp.MustCompile(`-javaagent:["']?([^\n;|&]*?\.jar)(?:$|[[:space:]"'=;|&)])`)

func javaAgentArgumentPaths(arguments []string) []string {
	var paths []string
	for _, argument := range arguments {
		if target, ok := strings.CutPrefix(argument, "-javaagent:"); ok {
			target, _, _ = strings.Cut(target, "=")
			paths = append(paths, strings.Trim(target, "\"'"))
			continue
		}
		if !strings.Contains(argument, "-javaagent:") {
			continue
		}
		// Honor quoted paths, including shell delimiters inside the quotes.
		quoted, _ := javaAgentPaths(argument)
		paths = append(paths, quoted...)
		// Also recognize references in assignments and paths with escaped
		// spaces without expanding variables or evaluating the script.
		for _, match := range shellJavaAgentPath.FindAllStringSubmatch(argument, -1) {
			paths = append(paths, match[1])
		}
	}
	return paths
}

var jacocoJar = regexp.MustCompile(`^(jacoco(agent)?|org\.jacoco\.agent)(-[0-9][a-zA-Z0-9._-]*)?\.jar$`)

func hasTracingAgent(paths []string) bool {
	for _, target := range paths {
		if !jacocoJar.MatchString(path.Base(target)) {
			return true
		}
	}
	return false
}

var shellEnvReference = regexp.MustCompile(`\$(\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)`)

// The Java launcher consumes the operand of a class/module-path option.
// After the launch target, all remaining arguments belong to the application.
func javaLaunchConflict(args []string, env map[string]string, shell, javaRule bool) bool {
	for i := 0; i < len(args); i++ {
		word := args[i]
		switch word {
		case "-jar", "-m", "--module", "--":
			return false
		case "-cp", "-classpath", "--class-path", "-p", "--module-path", "--upgrade-module-path",
			"--add-modules", "--limit-modules", "--add-reads", "--add-exports", "--add-opens",
			"--patch-module", "--enable-native-access", "--source":
			i++
			continue
		}
		if strings.HasPrefix(word, "--module=") {
			return false
		}
		// A shell parameter with a default can still supply JVM flags.
		// Continue inspecting options until the actual Java launch target.
		if name, ok := javaFlagReference(word, shell); ok {
			flags, known := env[name]
			if containsJavaAgentArgument(flags) || (shell && containsJavaAgentArgument(word)) || javaRule && !known {
				return true
			}
			continue
		}
		// An @file can expand to JVM options before another visible flag.
		if strings.HasPrefix(word, "@") {
			continue
		}
		if !strings.HasPrefix(word, "-") {
			return false
		}
		if containsJavaAgentArgument(word) {
			return true
		}
	}
	return false
}

var shellOptionParameter = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*):?[-+=?]`)

func javaFlagReference(word string, shell bool) (string, bool) {
	if !strings.HasPrefix(word, "$") {
		return "", false
	}
	if strings.HasPrefix(word, "$(") && strings.HasSuffix(word, ")") {
		return word[2 : len(word)-1], true
	}
	if shell {
		if match := shellOptionParameter.FindStringSubmatch(word); match != nil {
			return match[1], true
		}
		if shellEnvReference.FindString(word) == word {
			return strings.Trim(word[1:], "{}"), true
		}
	}
	return "", false
}

func containsJavaAgentArgument(value string) bool {
	if !strings.Contains(value, "-javaagent:") {
		return false
	}
	agents := javaAgentArgumentPaths([]string{value})
	return len(agents) == 0 || hasTracingAgent(agents)
}

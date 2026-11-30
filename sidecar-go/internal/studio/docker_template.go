package studio

import "freeknowledge/engine/internal/docker"

// The Docker / Compose Challenge template: a tiny static site served by
// busybox httpd. The starter uses a floating tag, runs as root, and has an
// empty .dockerignore, so lint fails; the reference fixes all three and adds
// a health check. Every assertion type is filled in so authors can see the
// shape and edit from there. busybox keeps "Check lesson" fast: one small
// image to pull.
type dockerTpl struct {
	spec      docker.Spec
	starter   map[string]string
	reference map[string]string
}

const dockerMarkdownTemplate = `# %s

Explain the Docker idea here. Learners edit the files on the right and click
**Build & Test**: the engine lints the Dockerfile, builds the image on their machine,
starts it, and checks it over HTTP.

## Your task

The site works, but the image isn't production-ready. Fix the ` + "`Dockerfile`" + `:

1. Pin the base image to a version (no ` + "`:latest`" + `).
2. Run the server as a non-root user.
3. List ` + "`.git`" + ` in ` + "`.dockerignore`" + `.
`

func dockerTemplate() dockerTpl {
	return dockerTpl{
		spec: docker.Spec{
			Mode: docker.ModeRuntime,
			LintRules: &docker.LintRules{
				ForbidLatestTag:     true,
				RequireNonRootUser:  true,
				RequireDockerignore: true,
				DockerignoreEntries: []string{".git"},
			},
			BuildAssertions: &docker.BuildAssertions{
				MaxSizeMB:            10,
				ExpectedExposedPorts: []string{"8080"},
			},
			RuntimeAssertions: &docker.RuntimeAssertions{
				HTTPChecks: []docker.HTTPCheck{{Port: 8080, Path: "/", ExpectStatus: 200, BodyContains: "Hello"}},
				ExecChecks: []docker.ExecCheck{{Name: "The server doesn't run as root", Command: []string{"sh", "-c", "id -u"}, ExpectExitCode: 0, StdoutMatches: `^[1-9][0-9]*\s*$`}},
			},
		},
		starter: map[string]string{
			"Dockerfile": `FROM busybox:latest
COPY site/ /www/
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
`,
			".dockerignore":   "",
			"site/index.html": "<!doctype html>\n<h1>Hello from Docker</h1>\n",
		},
		reference: map[string]string{
			"Dockerfile": `FROM busybox:1.36
RUN adduser -D -u 10001 web
COPY site/ /www/
USER web
EXPOSE 8080
HEALTHCHECK CMD wget -q -O /dev/null http://localhost:8080/ || exit 1
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
`,
			".dockerignore": ".git\n",
		},
	}
}

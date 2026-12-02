package config

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func readDeploy(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../deploy/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The image's /tmp must be writable by user 65532 under a tmpfs: a
// tmpfs takes the mode of the directory below it, and COPY of a
// directory to /tmp creates /tmp with mode 0755 owned by root (found by
// deploy/e2e/run.sh: every worker stopped at start).
func TestDockerfileTmp(t *testing.T) {
	d := readDeploy(t, "Dockerfile")
	if regexp.MustCompile(`(?m)^COPY .*\s/tmp/?\s*$`).MatchString(d) {
		t.Error("Dockerfile copies a directory to /tmp; the target would get mode 0755")
	}
	if !strings.Contains(d, "chmod 1777 /out/root/tmp") || !strings.Contains(d, "COPY --from=build /out/root/ /") {
		t.Error("Dockerfile does not copy /tmp with mode 1777 as part of a tree")
	}
}

// The SFTP server's upload directory is a volume, owned by root unless
// a script hands it to the user before sshd starts (found by
// deploy/e2e/run.sh: retention to SFTP failed with permission denied).
func TestComposeSFTPUploadDir(t *testing.T) {
	c := readDeploy(t, "docker-compose.yml")
	if !strings.Contains(c, "./sftp/upload-dir.sh:/etc/sftp.d/upload-dir.sh:ro") {
		t.Error("docker-compose.yml does not mount sftp/upload-dir.sh")
	}
	s := readDeploy(t, "sftp/upload-dir.sh")
	if !strings.Contains(s, "chown 1001:users /home/invocheck/upload") {
		t.Errorf("upload-dir.sh does not give the upload directory to the user:\n%s", s)
	}
	if !strings.Contains(c, `command: ["invocheck::1001:1001:upload"]`) {
		t.Error("the SFTP user is no longer uid 1001 with directory upload; update upload-dir.sh")
	}
}

// Every invocheck service of the compose file serves metrics, and only
// the gateway's are published, on the loopback interface.
func TestComposeMetrics(t *testing.T) {
	c := readDeploy(t, "docker-compose.yml")
	if n := strings.Count(c, `INVOCHECK_METRICS_LISTEN: ":9100"`); n != 3 { // server, worker1 (worker2 shares it), measurement
		t.Errorf("INVOCHECK_METRICS_LISTEN set %d times, want 3", n)
	}
	if !strings.Contains(c, `"127.0.0.1:9100:9100"`) || strings.Count(c, "9100:9100") != 1 {
		t.Error("the gateway's metrics are not published on the loopback interface only")
	}
}

// The Linux packages: the unit, the sysusers and tmpfiles entries, the
// nfpm contents and the example configuration must name the same user,
// paths and binary.
func TestLinuxPackagingConsistent(t *testing.T) {
	unit := readDeploy(t, "linux/invocheck-server.service")
	sysusers := readDeploy(t, "linux/sysusers.conf")
	tmpfiles := readDeploy(t, "linux/tmpfiles.conf")
	nfpm := readDeploy(t, "linux/nfpm.yaml")
	example := readDeploy(t, "server.example.yaml")
	has := func(file, text, want string) {
		t.Helper()
		if !strings.Contains(text, want) {
			t.Errorf("%s does not contain %q", file, want)
		}
	}
	has("invocheck-server.service", unit, "\nExecStart=/usr/bin/invocheck-server -config /etc/invocheck/server.yaml\n")
	has("invocheck-server.service", unit, "\nUser=invocheck\n")
	has("invocheck-server.service", unit, "\nStateDirectory=invocheck\n")
	has("invocheck-server.service", unit, "\nCapabilityBoundingSet=\n")
	has("invocheck-server.service", unit, "\nProtectSystem=strict\n")
	has("invocheck-server.service", unit, "\nNoNewPrivileges=yes\n")
	has("invocheck-server.service", unit, "\nSystemCallFilter=@system-service\n")
	if strings.Contains(unit, "DynamicUser=") {
		t.Error("the unit uses DynamicUser=; the packages create the user invocheck")
	}
	has("sysusers.conf", sysusers, "\nu invocheck - ")
	has("tmpfiles.conf", tmpfiles, "\nd /etc/invocheck     0750 root      invocheck -\n")
	has("tmpfiles.conf", tmpfiles, "\nd /var/lib/invocheck 0700 invocheck invocheck -\n")
	has("server.example.yaml", example, "\ndata_dir: /var/lib/invocheck ")
	for _, dst := range []string{
		"/usr/bin/invocheck-server",
		"/usr/lib/systemd/system/invocheck-server.service",
		"/usr/lib/systemd/system/invocheck-server.socket",
		"/usr/lib/sysusers.d/invocheck-server.conf",
		"/usr/lib/tmpfiles.d/invocheck-server.conf",
		"/etc/invocheck/server.yaml",
	} {
		has("nfpm.yaml", nfpm, "dst: "+dst+"\n")
	}
	if !regexp.MustCompile(`dst: /etc/invocheck/server.yaml\n\s+type: config\|noreplace\n`).MatchString(nfpm) {
		t.Error("nfpm.yaml: server.yaml is not a config|noreplace file")
	}
	// The default listener of the socket unit is http.listen's.
	has("invocheck-server.socket", readDeploy(t, "linux/invocheck-server.socket"), "\nListenStream=8080\n")
	has("server.example.yaml", example, "listen: \":8080\"")
}

// Every INVOCHECK_ variable the deployment files set or name is a key of
// the configuration (or one of the few the programs read themselves): an
// unknown one is ignored by Load without a word, so a typo in a compose
// file would leave the setting at its default (the HA stack on SQLite, a
// worker without its secret) and only show at run time.
func TestDeployEnvironmentKnown(t *testing.T) {
	known := map[string]bool{
		"INVOCHECK_CONFIG":     true, // -config
		"INVOCHECK_MASTER_KEY": true, // a ${} reference in the examples
	}
	var c Config
	walk(reflect.ValueOf(&c).Elem(), "", func(_ reflect.Value, key string) { known[EnvName(key)] = true })
	name := regexp.MustCompile(`INVOCHECK_[A-Z0-9_]+`)
	for _, f := range []string{"docker-compose.yml", "compose-server.yaml", "ha/compose.ha.yml", "e2e/compose.e2e.yml",
		"e2e/run.sh", "Dockerfile", "linux/invocheck-server.service", "server.example.yaml"} {
		for _, v := range name.FindAllString(readDeploy(t, f), -1) {
			if !known[v] && !strings.HasPrefix(v, "INVOCHECK_TEST_") {
				t.Errorf("%s: %s is no configuration key", f, v)
			}
		}
	}
}

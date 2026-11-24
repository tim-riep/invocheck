package config

import (
	"os"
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

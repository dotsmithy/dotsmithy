package cli

import (
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"go.kreikol.dev/dotsmithy/internal/ui"
)

// fakeSystem sustituye lookPath e installSystemPackages por un sistema de
// mentira: present son los comandos que «hay», e install los añade según los
// paquetes que se instalen (por la tabla de tools). Devuelve qué se instaló.
func fakeSystem(t *testing.T, present map[string]bool, installErr error) *[][]string {
	t.Helper()
	oldLook, oldInstall := lookPath, installSystemPackages
	t.Cleanup(func() { lookPath, installSystemPackages = oldLook, oldInstall })

	var installed [][]string
	lookPath = func(cmd string) (string, error) {
		if present[cmd] {
			return "/usr/bin/" + cmd, nil
		}
		return "", exec.ErrNotFound
	}
	installSystemPackages = func(pkgs []string, _ *ui.Phase) error {
		installed = append(installed, pkgs)
		if installErr != nil {
			return installErr
		}
		all := append(append([]requiredTool{}, cloneTools...), sshTools...)
		for _, p := range pkgs {
			for _, tool := range all {
				if tool.pkg == p {
					present[tool.cmd] = true
				}
			}
		}
		return nil
	}
	return &installed
}

func TestToolsForRemote(t *testing.T) {
	https := toolsForRemote("https://github.com/x/y.git")
	if len(https) != len(cloneTools) {
		t.Errorf("por HTTPS solo hace falta git; tengo %v", https)
	}
	ssh := toolsForRemote("git@github.com:x/y.git")
	if len(ssh) != len(cloneTools)+len(sshTools) {
		t.Errorf("por SSH hace falta también el cliente SSH; tengo %v", ssh)
	}
}

func TestEnsureToolsNoHaceNadaSiEstaTodo(t *testing.T) {
	installed := fakeSystem(t, map[string]bool{"git": true, "ssh": true, "ssh-keygen": true, "ssh-keyscan": true}, nil)
	if err := ensureTools(nil, toolsForRemote("git@github.com:x/y.git"), false); err != nil {
		t.Fatal(err)
	}
	if len(*installed) != 0 {
		t.Errorf("no debería instalar nada; instaló %v", *installed)
	}
}

func TestEnsureToolsInstalaLoQueFaltaSinRepetirPaquete(t *testing.T) {
	// Máquina pelada: ni git ni cliente SSH.
	installed := fakeSystem(t, map[string]bool{}, nil)
	if err := ensureTools(nil, toolsForRemote("git@github.com:x/y.git"), false); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"git-core", "openssh-clients"}}
	if !reflect.DeepEqual(*installed, want) {
		t.Errorf("quiero instalar %v de una vez, tengo %v", want, *installed)
	}
}

func TestEnsureToolsDryRunNoInstala(t *testing.T) {
	installed := fakeSystem(t, map[string]bool{}, nil)
	if err := ensureTools(nil, toolsForRemote("https://github.com/x/y.git"), true); err != nil {
		t.Fatal(err)
	}
	if len(*installed) != 0 {
		t.Errorf("en dry-run no se instala nada; instaló %v", *installed)
	}
}

func TestEnsureToolsFallaSiNoPuedeInstalar(t *testing.T) {
	fakeSystem(t, map[string]bool{}, errors.New("sin red"))
	err := ensureTools(nil, toolsForRemote("https://github.com/x/y.git"), false)
	if err == nil || !strings.Contains(err.Error(), "git-core") {
		t.Errorf("esperaba un error que nombre el paquete; tengo %v", err)
	}
}

func TestEnsureToolsFallaSiTrasInstalarSigueFaltando(t *testing.T) {
	fakeSystem(t, map[string]bool{}, nil)
	// El «instalador» dice que bien, pero no deja git en el PATH.
	installSystemPackages = func([]string, *ui.Phase) error { return nil }
	err := ensureTools(nil, toolsForRemote("https://github.com/x/y.git"), false)
	if err == nil || !strings.Contains(err.Error(), "sigo sin encontrar git") {
		t.Errorf("esperaba que avisara de que git sigue sin estar; tengo %v", err)
	}
}

func TestCloneErrorAccessDenied(t *testing.T) {
	cases := map[string]bool{
		"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.": true,
		"ERROR: Repository not found.\nfatal: No se pudo leer del repositorio remoto.":                  true,
		"ssh: connect to host github.com port 22: Connection timed out":                                 false,
		"fatal: repository '/tmp/no-existe' does not exist":                                             false,
		"": false,
	}
	for stderr, want := range cases {
		ce := &cloneError{remote: "git@github.com:x/y.git", stderr: stderr, err: errors.New("exit status 128")}
		if got := ce.accessDenied(); got != want {
			t.Errorf("accessDenied(%q): quiero %v, tengo %v", stderr, want, got)
		}
	}
}

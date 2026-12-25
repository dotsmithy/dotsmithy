package selfupdate

import (
	"bytes"
	"os"
	"slices"
	"testing"
	"text/template"

	"gopkg.in/yaml.v3"

	"go.kreikol.dev/dotsmithy/internal/version"
)

// contractBroken es lo que hay que saber si falla este test.
const contractBroken = `los dots ya instalados buscan estos nombres para actualizarse («dots self update»).
Si cambian, no podrán pasar a la versión nueva y habrá que ir máquina por máquina con el
instalador. No arregles el test cambiando los nombres que espera: deja los de siempre`

// Lo que publica .goreleaser.yaml tiene que seguir siendo lo que buscan los dots ya
// instalados. Los nombres están escritos tal cual a propósito, sin sacarlos del código:
// cambiar los dos sitios a la vez también rompe a los que ya están en la calle.
func TestReleaseNamesAreAContract(t *testing.T) {
	data, err := os.ReadFile("../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Project string `yaml:"project_name"`
		Builds  []struct {
			Binary string   `yaml:"binary"`
			OS     []string `yaml:"goos"`
			Arch   []string `yaml:"goarch"`
		} `yaml:"builds"`
		Archives []struct {
			Formats []string `yaml:"formats"`
			Name    string   `yaml:"name_template"`
			Wrap    any      `yaml:"wrap_in_directory"`
		} `yaml:"archives"`
		Checksum struct {
			Name      string `yaml:"name_template"`
			Algorithm string `yaml:"algorithm"`
			Split     bool   `yaml:"split"`
		} `yaml:"checksum"`
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Builds) != 1 || len(cfg.Archives) != 1 {
		t.Fatalf("esperaba un build y un paquete, hay %d y %d: revisa este test", len(cfg.Builds), len(cfg.Archives))
	}
	build, archive := cfg.Builds[0], cfg.Archives[0]

	for v, names := range map[string]map[string]string{
		"1.2.0":               {"amd64": "dotsmithy_1.2.0_linux_amd64.tar.gz", "arm64": "dotsmithy_1.2.0_linux_arm64.tar.gz"},
		"1.2.0-rc.10":         {"amd64": "dotsmithy_1.2.0-rc.10_linux_amd64.tar.gz"},
		"1.2.0-beta.termux.3": {"arm64": "dotsmithy_1.2.0-beta.termux.3_linux_arm64.tar.gz"},
	} {
		for arch, want := range names {
			tmpl, err := template.New("name").Parse(archive.Name)
			if err != nil {
				t.Fatal(err)
			}
			var published bytes.Buffer
			err = tmpl.Execute(&published, map[string]string{"ProjectName": cfg.Project, "Version": v, "Os": "linux", "Arch": arch})
			if err != nil {
				t.Fatal(err)
			}
			if got := published.String() + ".tar.gz"; got != want {
				t.Errorf(".goreleaser.yaml publica %s y tenía que ser %s: %s", got, want, contractBroken)
			}
			parsed, err := version.Parse("v" + v)
			if err != nil {
				t.Fatal(err)
			}
			if got := PackageName(parsed, "linux", arch); got != want {
				t.Errorf("dots busca %s y tenía que ser %s: %s", got, want, contractBroken)
			}
		}
	}

	if !slices.Equal(archive.Formats, []string{"tar.gz"}) || (archive.Wrap != nil && archive.Wrap != false) {
		t.Errorf("el paquete tiene que ser un .tar.gz con el binario en la raíz: %s", contractBroken)
	}
	if build.Binary != "dots" || binaryName != "dots" {
		t.Errorf("el binario del paquete se tiene que llamar «dots»: %s", contractBroken)
	}
	if !slices.Contains(build.OS, "linux") || !slices.Contains(build.Arch, "amd64") || !slices.Contains(build.Arch, "arm64") {
		t.Errorf("faltan plataformas que ya se publicaban: %s", contractBroken)
	}
	if cfg.Checksum.Name != "checksums.txt" || checksumsName != "checksums.txt" || cfg.Checksum.Split ||
		(cfg.Checksum.Algorithm != "" && cfg.Checksum.Algorithm != "sha256") {
		t.Errorf("las sumas tienen que ir en un solo checksums.txt, en sha256: %s", contractBroken)
	}
}

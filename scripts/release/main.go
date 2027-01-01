// O programa release monta, numa pasta, o que será publicado. Ele não publica
// nada.
//
//	go run ./scripts/release -version v0.1.0 -out dist
//
// Em dist/:
//
//   - fire-flower-go-libs/: o conteúdo do repositório das bibliotecas, um módulo
//     por plataforma;
//   - fire-flower-go/: este módulo, com as bibliotecas na versão pedida;
//   - proxy/: os dois como um GOPROXY de arquivos, para testar o `go get` antes
//     de publicar (scripts/release-test.sh).
package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	mainModule = "github.com/evertondays/fire-flower-go"
	libsModule = mainModule + "-libs"
	library    = "libfire_flower_ffi.a"
	notices    = "THIRD_PARTY_NOTICES.txt"
)

func main() {
	version := flag.String("version", "", "a versão, como v0.1.0")
	out := flag.String("out", "dist", "a pasta de saída, refeita do zero")
	partial := flag.Bool("partial", false, "aceita plataformas sem a biblioteca compilada (só para testes)")
	flag.Parse()
	if err := release(*version, *out, *partial); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func release(version, out string, partial bool) error {
	if !regexp.MustCompile(`^v[01]\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`).MatchString(version) {
		return fmt.Errorf("versão inválida: %q (v0 ou v1, como v0.1.0)", version)
	}
	// Só apaga uma pasta que este programa fez.
	marker := filepath.Join(out, ".release")
	if _, err := os.Stat(out); err == nil {
		if _, err := os.Stat(marker); err != nil {
			return fmt.Errorf("%s existe e não foi feita por este programa", out)
		}
		if err := os.RemoveAll(out); err != nil {
			return err
		}
	}
	if err := write(marker, version+"\n"); err != nil {
		return err
	}

	mods, err := filepath.Glob("lib/*/go.mod")
	if err != nil {
		return err
	}
	if len(mods) == 0 {
		return errors.New("rode na raiz do repositório")
	}
	proxy := filepath.Join(out, "proxy")
	edits := []string{"mod", "edit"}
	for _, mod := range mods {
		source := filepath.Dir(mod)
		platform := filepath.Base(source)
		target := filepath.Join(out, "fire-flower-go-libs", platform)
		for _, name := range []string{"go.mod", "lib.go", library} {
			err := copyFile(filepath.Join(source, name), filepath.Join(target, name))
			if errors.Is(err, fs.ErrNotExist) && name == library && partial {
				fmt.Println("sem biblioteca:", platform)
				continue
			}
			if err != nil {
				return err
			}
		}
		// Cada módulo é baixado sozinho: leva as licenças do que embute.
		for _, name := range []string{"LICENSE", notices} {
			if err := copyFile(name, filepath.Join(target, name)); err != nil {
				return err
			}
		}
		module := libsModule + "/" + platform
		if err := addToProxy(proxy, module, version, target); err != nil {
			return err
		}
		edits = append(edits, "-require="+module+"@"+version, "-dropreplace="+module)
	}

	// E as mesmas na raiz, para quem chegar pelo GitHub.
	libs := filepath.Join(out, "fire-flower-go-libs")
	for from, to := range map[string]string{"LICENSE": "LICENSE", notices: notices, "lib/README.md": "README.md"} {
		if err := copyFile(from, filepath.Join(libs, to)); err != nil {
			return err
		}
	}

	target := filepath.Join(out, "fire-flower-go")
	files, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		return err
	}
	for name := range strings.SplitSeq(strings.TrimRight(string(files), "\x00"), "\x00") {
		if strings.HasPrefix(name, "lib/") {
			continue // módulos próprios
		}
		if err := copyFile(name, filepath.Join(target, name)); err != nil {
			return err
		}
	}
	edit := exec.Command("go", edits...)
	edit.Dir, edit.Stderr = target, os.Stderr
	if err := edit.Run(); err != nil {
		return err
	}
	return addToProxy(proxy, mainModule, version, target)
}

// addToProxy põe o módulo de dir no formato que o comando go lê de um GOPROXY
// (go.dev/ref/mod#goproxy-protocol).
func addToProxy(proxy, module, version, dir string) error {
	base := filepath.Join(proxy, filepath.FromSlash(module), "@v")
	info, err := json.Marshal(map[string]any{"Version": version, "Time": time.Now().UTC()})
	if err != nil {
		return err
	}
	if err := write(filepath.Join(base, "list"), version+"\n"); err != nil {
		return err
	}
	if err := write(filepath.Join(base, version+".info"), string(info)); err != nil {
		return err
	}
	if err := copyFile(filepath.Join(dir, "go.mod"), filepath.Join(base, version+".mod")); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(base, version+".zip"))
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		w, err := z.Create(module + "@" + version + "/" + filepath.ToSlash(name))
		if err != nil {
			return err
		}
		source, err := os.Open(path)
		if err != nil {
			return err
		}
		defer source.Close()
		_, err = io.Copy(w, source)
		return err
	})
	if err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	if size, err := f.Stat(); err == nil {
		fmt.Printf("%-62s %5.1f MB\n", module, float64(size.Size())/1e6)
	}
	return nil
}

func write(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

func copyFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	target, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

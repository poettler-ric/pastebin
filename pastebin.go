package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/go-github/v93/github"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// buildGist assembles a gist from the given files. If no files are given, the
// content of stdin is used instead (as file "stdin").
func buildGist(files []string, stdin io.Reader, public bool) (*github.CreateGistRequest, error) {
	gist := &github.CreateGistRequest{
		Public: &public,
		Files:  make(map[github.GistFilename]*github.CreateGistFile),
	}

	if len(files) > 0 {
		for _, f := range files {
			// ./a.txt is fine, dir/a.txt is not (gists have no directories)
			name := filepath.Clean(f)
			if name != filepath.Base(name) {
				return nil, errors.New("file must not be in a subdirectory")
			}
			bytes, err := os.ReadFile(f)
			if err != nil {
				return nil, fmt.Errorf("error while reading %s: %w", f, err)
			}
			gist.Files[github.GistFilename(name)] = &github.CreateGistFile{
				Content: string(bytes),
			}
		}
		return gist, nil
	}

	bytes, err := io.ReadAll(stdin)
	if err != nil {
		return nil, fmt.Errorf("error while reading stdin: %w", err)
	}
	gist.Files["stdin"] = &github.CreateGistFile{
		Content: string(bytes),
	}
	return gist, nil
}

// postGist creates the gist and returns the url of it.
func postGist(ctx context.Context, client *github.Client, req *github.CreateGistRequest) (string, error) {
	gist, _, err := client.Gists.Create(ctx, *req)
	if err != nil {
		return "", fmt.Errorf("error while creating gist: %w", err)
	}
	if gist.HTMLURL == nil {
		return "", errors.New("error while creating gist: response contains no url")
	}
	return *gist.HTMLURL, nil
}

// requireToken fails if no token is configured.
func requireToken(token string) error {
	if strings.TrimSpace(token) == "" {
		return errors.New("no github token: use --token or set token in the config file (see README)")
	}
	return nil
}

// configDirs returns the directories searched for the config file, most
// preferred first: the user config dir (e.g. $XDG_CONFIG_HOME/pastebin or
// ~/.config/pastebin on linux) and the legacy ~/.pastebin.
func configDirs() []string {
	var dirs []string
	if dir, err := os.UserConfigDir(); err == nil {
		dirs = append(dirs, filepath.Join(dir, "pastebin"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".pastebin"))
	}
	return dirs
}

// readConfig reads the config file pastebin.* from the first of dirs which
// contains one. No file at all is fine, an unreadable or invalid one is an
// error.
func readConfig(v *viper.Viper, dirs ...string) error {
	v.SetConfigName("pastebin")
	for _, dir := range dirs {
		v.AddConfigPath(dir)
	}
	err := v.ReadInConfig()
	var notFound viper.ConfigFileNotFoundError
	if err != nil && !errors.As(err, &notFound) {
		return fmt.Errorf("error while reading config: %w", err)
	}
	return nil
}

func main() {
	// read config
	if err := readConfig(viper.GetViper(), configDirs()...); err != nil {
		log.Fatalln(err)
	}

	pflag.StringP("token", "t", "", "github api token to use")
	pflag.BoolP("public", "p", false, "create public gist")
	pflag.Parse()
	viper.BindPFlags(pflag.CommandLine)

	if err := requireToken(viper.GetString("token")); err != nil {
		log.Fatalln(err)
	}

	// create client
	ctx := context.Background()
	client, err := github.NewClient(github.WithAuthToken(viper.GetString("token")))
	if err != nil {
		log.Fatalf("error while creating client: %v", err)
	}

	// create gist
	gist, err := buildGist(pflag.Args(), os.Stdin, viper.GetBool("public"))
	if err != nil {
		log.Fatalln(err)
	}

	// post gist
	url, err := postGist(ctx, client, gist)
	if err != nil {
		log.Fatalln(err)
	}
	fmt.Println(url)
}

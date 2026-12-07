package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gitsang/configer"
	"github.com/spf13/cobra"
)

type Config struct {
	// Model is a "provider/model" reference. Only the first slash separates
	// the two, since model names may themselves contain slashes.
	Model     string
	Providers map[string]ProviderConfig
	Timeout   string `default:"30s"`
	Stream    bool   `default:"true"`
}

var rootCmd = &cobra.Command{
	Use: "goldendict-llm",
	Run: func(cmd *cobra.Command, args []string) {
		run()
	},
}

var rootFlags = struct {
	ConfigPaths []string
	UserInput   string
	NoStream    bool
}{}

var serveFlags = struct {
	Token    string
	PortFile string
}{}

var cfger *configer.Configer

func joinArgs(args []string) string {
	return strings.Join(args, " ")
}

func init() {
	rootCmd.PersistentFlags().StringSliceVarP(&rootFlags.ConfigPaths, "config", "c", nil, "config file path")
	rootCmd.PersistentFlags().StringVarP(&rootFlags.UserInput, "content", "m", "", "user input content")
	rootCmd.PersistentFlags().BoolVar(&rootFlags.NoStream, "no-stream", false, "disable streaming output")
	rootCmd.PersistentFlags().StringVar(&serveFlags.Token, "serve-token", "", "internal: one-shot access token")
	rootCmd.PersistentFlags().StringVar(&serveFlags.PortFile, "serve-port-file", "", "internal: file to publish the listening port")
	_ = rootCmd.PersistentFlags().MarkHidden("serve-token")
	_ = rootCmd.PersistentFlags().MarkHidden("serve-port-file")
	rootCmd.Run = func(cmd *cobra.Command, args []string) {
		if serveFlags.Token != "" {
			if err := runServe(serveOptions{
				content:     rootFlags.UserInput,
				configPaths: rootFlags.ConfigPaths,
				token:       serveFlags.Token,
				portFile:    serveFlags.PortFile,
			}); err != nil {
				panic(err)
			}
			return
		}
		if len(args) > 0 {
			rootFlags.UserInput = joinArgs(args)
		}
		run()
	}

	cfger = configer.New(
		configer.WithTemplate(new(Config)),
		configer.WithEnvBind(
			configer.WithEnvPrefix("GOLDENDICT_LLM"),
			configer.WithEnvDelim("_"),
		),
		configer.WithFlagBind(
			configer.WithCommand(rootCmd),
			configer.WithFlagPrefix(""),
			configer.WithFlagDelim("."),
		),
	)
}

func run() {
	var c Config
	err := cfger.Load(&c, rootFlags.ConfigPaths...)
	if err != nil {
		panic(err)
	}

	if c.Stream && !rootFlags.NoStream {
		spawned, spawnErr := spawnStreamServer(rootFlags.UserInput, rootFlags.ConfigPaths)
		if spawnErr == nil {
			var shell string
			shell, spawnErr = RenderStreamShellToString(spawned.rootID, spawned.baseURL, spawned.token)
			if spawnErr == nil {
				fmt.Print(shell)
				return
			}
		}
		fmt.Fprintf(os.Stderr, "streaming unavailable, falling back to blocking output: %v\n", spawnErr)
	}

	// provider target
	target, err := c.CurrentTarget()
	if err != nil {
		panic(err)
	}

	// http client
	timeout, err := time.ParseDuration(c.Timeout)
	if err != nil {
		panic(fmt.Sprintf("Invalid timeout: %v", err))
	}
	httpClient := &http.Client{
		Timeout: timeout,
	}

	// translator
	translator := NewTranslator(target,
		WithHTTPClient(httpClient),
	)

	if input, found := strings.CutPrefix(rootFlags.UserInput, "S:"); !found {
		result, err := translator.TranslateWord(input)
		if err != nil {
			panic(err)
		}
		fmt.Println(result)
	} else {
		result, err := translator.TranslateSentense(input)
		if err != nil {
			panic(err)
		}
		fmt.Println(result)
	}
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		panic(err)
	}
}

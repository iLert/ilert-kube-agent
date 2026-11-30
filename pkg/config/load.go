package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"github.com/iLert/ilert-kube-agent/pkg/utils"
	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

const (
	podLinkEnvPrefix  = "ILERT_LINKS_PODS_"
	nodeLinkEnvPrefix = "ILERT_LINKS_NODES_"
)

var runOnce bool

func (cfg *Config) SetRunOnce(r bool) {
	runOnce = r
}

func (cfg *Config) GetRunOnce() bool {
	return runOnce
}

// SetConfigFile set config file path and read it into struct
func (cfg *Config) SetConfigFile(cfgFile string) {
	if cfgFile != "" {
		log.Debug().Str("file", cfgFile).Msg("Reading config file")
		viper.SetConfigFile(cfgFile)
		err := viper.ReadInConfig()
		if err != nil {
			log.Fatal().Err(err).Msg("Unable to read config")
		}
	}
}

// Load reads config from file, envs or flags
func (cfg *Config) Load() {
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	viper.SetEnvPrefix("ilert")
	viper.AutomaticEnv()

	err := viper.Unmarshal(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("Unable to decode config")
	}

	if cfg.Links.Pods == nil {
		cfg.Links.Pods = make([]ConfigLinksSetting, 0)
	}
	if cfg.Links.Nodes == nil {
		cfg.Links.Nodes = make([]ConfigLinksSetting, 0)
	}

	podLinks, nodeLinks := linksFromEnv(os.Environ())
	cfg.Links.Pods = append(cfg.Links.Pods, podLinks...)
	cfg.Links.Nodes = append(cfg.Links.Nodes, nodeLinks...)

	ilertAPIKeyEnv := utils.GetEnv("ILERT_API_KEY", "")
	if ilertAPIKeyEnv != "" {
		cfg.Settings.APIKey = ilertAPIKeyEnv
	}

	namespaceEnv := utils.GetEnv("NAMESPACE", "")
	if namespaceEnv != "" {
		cfg.Settings.Namespace = namespaceEnv
	}

	logLevelEnv := utils.GetEnv("LOG_LEVEL", "")
	if logLevelEnv != "" {
		cfg.Settings.Log.Level = logLevelEnv
	}

	httpAuthorizationKeyEnv := utils.GetEnv("HTTP_AUTHORIZATION_KEY", "")
	if httpAuthorizationKeyEnv != "" {
		cfg.Settings.HttpAuthorizationKey = httpAuthorizationKeyEnv
	}

	cfg.Validate()

	// Base64 encoded kubeconfig
	encodedKubeConfig := utils.GetEnv("KUBECONFIG", "")
	if encodedKubeConfig != "" {
		kubeConfigBytes, err := base64.StdEncoding.DecodeString(encodedKubeConfig)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to decode kubeconfig from base64")
		}

		kubeConfigPath := "/tmp/kubeconfig"
		if err := os.WriteFile(kubeConfigPath, kubeConfigBytes, 0o600); err != nil {
			log.Fatal().Err(err).Msg(fmt.Sprintf("Failed to write %s file", kubeConfigPath))
		}
		cfg.Settings.KubeConfig = kubeConfigPath
	}

	cfg.initializeClients()
}

// linksFromEnv turns ILERT_LINKS_PODS_<NAME>=<href> and
// ILERT_LINKS_NODES_<NAME>=<href> entries of environ into links. The link
// text is <NAME> with underscores as spaces, in title case.
func linksFromEnv(environ []string) (pods, nodes []ConfigLinksSetting) {
	title := cases.Title(language.Und)
	for _, e := range environ {
		key, href, _ := strings.Cut(e, "=")
		if name, ok := strings.CutPrefix(key, podLinkEnvPrefix); ok {
			pods = append(pods, ConfigLinksSetting{
				Name: title.String(strings.ReplaceAll(name, "_", " ")),
				Href: href,
			})
		}
		if name, ok := strings.CutPrefix(key, nodeLinkEnvPrefix); ok {
			nodes = append(nodes, ConfigLinksSetting{
				Name: title.String(strings.ReplaceAll(name, "_", " ")),
				Href: href,
			})
		}
	}
	return pods, nodes
}

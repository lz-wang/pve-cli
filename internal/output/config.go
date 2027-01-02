package output

import (
	"fmt"
	"io"
	"strings"
)

type ConfigProfileSummary struct {
	Name     string `json:"name" yaml:"name"`
	Endpoint string `json:"endpoint" yaml:"endpoint"`
}

type ConfigReport struct {
	Path     string             `json:"path" yaml:"path"`
	Profiles []ConfigProfileRow `json:"profiles" yaml:"profiles"`
}

// ConfigProfileRow exposes credential references only.
type ConfigProfileRow struct {
	Name               string `json:"name" yaml:"name"`
	Current            bool   `json:"current" yaml:"current"`
	Endpoint           string `json:"endpoint" yaml:"endpoint"`
	TokenID            string `json:"token_id" yaml:"token_id"`
	TokenSecretFile    string `json:"token_secret_file,omitempty" yaml:"token_secret_file,omitempty"`
	TokenSecretEnv     string `json:"token_secret_env,omitempty" yaml:"token_secret_env,omitempty"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify" yaml:"insecure_skip_verify"`
	Timeout            string `json:"timeout" yaml:"timeout"`
	DefaultOutput      string `json:"default_output" yaml:"default_output"`
	SSHHost            string `json:"ssh_host,omitempty" yaml:"ssh_host,omitempty"`
	SSHNode            string `json:"ssh_node,omitempty" yaml:"ssh_node,omitempty"`
	SSHPort            int    `json:"ssh_port,omitempty" yaml:"ssh_port,omitempty"`
	SSHKnownHosts      string `json:"ssh_known_hosts,omitempty" yaml:"ssh_known_hosts,omitempty"`
	SSHUser            string `json:"ssh_user,omitempty" yaml:"ssh_user,omitempty"`
	SSHIdentityFile    string `json:"ssh_identity_file,omitempty" yaml:"ssh_identity_file,omitempty"`
}

// WriteConfigProfileList renders only profile names and endpoints.
func WriteConfigProfileList(w io.Writer, rows []ConfigProfileSummary) error {
	t := grid("PROFILE", "ENDPOINT")
	for _, r := range rows {
		t.row(configCell(r.Name), configCell(r.Endpoint))
	}
	return t.print(w, "profiles", "ENDPOINT")
}

// WriteConfigProfiles renders each profile as a field/value table.
func WriteConfigProfiles(w io.Writer, rows []ConfigProfileRow) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "No matching profiles.")
		return err
	}
	for i, row := range rows {
		if i > 0 {
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
		}
		t := grid("FIELD", "VALUE")
		fields := [][2]string{
			{"Profile", row.Name},
			{"Current", formatBool(row.Current)},
			{"Endpoint", row.Endpoint},
			{"Token ID", row.TokenID},
			{"Token secret file", row.TokenSecretFile},
			{"Token secret env", row.TokenSecretEnv},
			{"Skip TLS verify", formatBool(row.InsecureSkipVerify)},
			{"Timeout", row.Timeout},
			{"Default output", row.DefaultOutput},
		}
		if row.SSHHost != "" {
			fields = append(fields,
				[2]string{"SSH host", row.SSHHost},
				[2]string{"SSH node", row.SSHNode},
				[2]string{"SSH port", fmt.Sprint(row.SSHPort)},
				[2]string{"SSH known hosts", row.SSHKnownHosts},
				[2]string{"SSH user", row.SSHUser},
				[2]string{"SSH identity file", row.SSHIdentityFile},
			)
		}
		for _, field := range fields {
			t.row(field[0], configCell(field[1]))
		}
		if err := t.print(w, ""); err != nil {
			return err
		}
	}
	return nil
}

func configCell(value string) string {
	return strings.NewReplacer(
		"\t", "\\t", "\r", "\\r", "\n", "\\n",
		"\u0085", "\\u0085", "\u2028", "\\u2028", "\u2029", "\\u2029",
	).Replace(empty(value))
}

// WriteConfigPath keeps the complete path copyable on narrow terminals.
func WriteConfigPath(w io.Writer, path string) error {
	path = singleLine(configCell(path))
	sep := " "
	if displayWidth("Config file: "+path) > terminalFor(w).width {
		sep = "\n  "
	}
	_, err := fmt.Fprintln(w, "Config file:"+sep+path)
	return err
}

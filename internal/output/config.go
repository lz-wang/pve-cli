package output

import (
	"fmt"
	"io"
	"strings"
)

// ConfigProfileRow contains display values for a local configuration profile.
// TokenSecret must contain a summary, never the complete stored secret.
type ConfigProfileRow struct {
	Name               string
	Current            bool
	Endpoint           string
	TokenID            string
	TokenSecretFile    string
	TokenSecretEnv     string
	InsecureSkipVerify bool
	Timeout            string
	DefaultOutput      string
	SSHHost            string
	SSHNode            string
	SSHPort            int
	SSHKnownHosts      string
	SSHUser            string
	SSHIdentityFile    string
}

// WriteConfigProfileList renders only profile names and endpoints.
func WriteConfigProfileList(w io.Writer, rows []ConfigProfileRow) error {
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
			if row.SSHPort == 0 {
				row.SSHPort = 22
			}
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

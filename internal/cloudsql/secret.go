package cloudsql

import (
	"context"
	"fmt"
	"strings"

	"github.com/nais/cli/internal/cloudsql/command/flag"
	"github.com/nais/cli/internal/naisapi"
	"github.com/nais/cli/internal/output"
	"github.com/nais/naistrix"
)

const (
	cloudSQLCommandPrefix = "nais cloudsql "

	ReasonPasswordRotate = cloudSQLCommandPrefix + "password rotate: Rotating database password"
	ReasonPrepareAccess  = cloudSQLCommandPrefix + "prepare: Preparing database for IAM user access"
	ReasonRevokeAccess   = cloudSQLCommandPrefix + "revoke: Revoking IAM user access from database"
	ReasonListUsers      = cloudSQLCommandPrefix + "users list: Listing database users"
	ReasonAddUser        = cloudSQLCommandPrefix + "users add: Adding database user"
	ReasonDropUser       = cloudSQLCommandPrefix + "users drop: Dropping database user"
	ReasonEnableAudit    = cloudSQLCommandPrefix + "enable-audit: Enabling audit logging"
	ReasonVerifyAudit    = cloudSQLCommandPrefix + "verify-audit: Verifying audit configuration"
)

type SecretValues struct{ values map[string]string }

func (s *SecretValues) Get(suffix string) string {
	for name, val := range s.values {
		if strings.HasSuffix(name, suffix) {
			return val
		}
	}
	return ""
}

// GetSecretValues retrieves Cloud SQL secret values through the audited API.
func GetSecretValues(ctx context.Context, appName, team, environment string, fl *flag.CloudSQL, reason string, out *naistrix.OutputWriter) (*SecretValues, error) {
	if reason == "" {
		reason = fl.Reason
		if reason == "" {
			return nil, fmt.Errorf("reason is required for accessing database secrets")
		}
	}
	return viewSecretValues(ctx, appName, team, environment, reason, out)
}

func viewSecretValues(ctx context.Context, appName, team, environment, auditReason string, out *naistrix.OutputWriter) (*SecretValues, error) {
	out.Printf("Using team %q\n", team)
	secretName := "google-sql-" + appName
	out.Debugf("Requesting access to Cloud SQL secret %q...\n", secretName)
	values, err := naisapi.ViewSecretValues(ctx, team, environment, secretName, auditReason)
	if err != nil {
		if strings.Contains(err.Error(), "not authorized") || strings.Contains(err.Error(), "Not authorized") {
			return nil, fmt.Errorf("you are not authorized to access this database. Make sure you are a member of team %q", team)
		}
		return nil, err
	}
	out.Debugf("%s Access granted.\n", output.Success)
	result := &SecretValues{values: make(map[string]string, len(values))}
	for _, v := range values {
		result.values[v.Name] = v.Value
	}
	return result, nil
}

func getSecretValuesWithUserReason(ctx context.Context, appName, team, environment, command, reason string, out *naistrix.OutputWriter) (*SecretValues, error) {
	if reason == "" {
		return nil, fmt.Errorf("reason is required for accessing database secrets (use --reason flag)")
	}
	if len(reason) < 10 {
		return nil, fmt.Errorf("reason must be at least 10 characters")
	}
	return viewSecretValues(ctx, appName, team, environment, cloudSQLCommandPrefix+command+": "+reason, out)
}

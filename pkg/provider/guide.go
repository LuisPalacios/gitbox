package provider

import (
	"fmt"
	"strings"
)

// TokenCreationURL returns the provider-specific URL where the user can create a PAT.
func TokenCreationURL(providerName, baseURL string) string {
	base := strings.TrimRight(baseURL, "/")
	switch providerName {
	case "github":
		return fmt.Sprintf("%s/settings/tokens/new", base)
	case "gitlab":
		return fmt.Sprintf("%s/-/user_settings/personal_access_tokens", base)
	case "gitea", "forgejo":
		return fmt.Sprintf("%s/user/settings/applications", base)
	case "bitbucket":
		// Bitbucket Cloud retired app passwords: an API token with scopes is
		// created in the Atlassian account, whatever the Bitbucket URL (#525).
		return bitbucketTokenURL
	default:
		return ""
	}
}

// bitbucketTokenURL is the Atlassian page that creates Bitbucket API tokens.
const bitbucketTokenURL = "https://id.atlassian.com/manage-profile/security/api-tokens"

// TokenRequiredScopes returns the scopes a gitbox PAT needs for a provider,
// in the provider's own vocabulary. Every PAT gitbox uses gets the same list:
// a Token account's PAT, an SSH companion PAT and the PAT a GCM account keeps
// for the API. It covers discovery, clone and fetch, the owner pickers and
// repo creation.
//
// Keep it in step with "Token scopes by capability" in docs/credentials.md.
func TokenRequiredScopes(providerName string) string {
	switch providerName {
	case "github":
		return "repo, read:org"
	case "gitlab":
		return "api"
	case "gitea", "forgejo":
		return "repository (Read and Write), user (Read), organization (Read)"
	case "bitbucket":
		return "read:user:bitbucket, read:workspace:bitbucket, read:repository:bitbucket, write:repository:bitbucket, admin:repository:bitbucket"
	default:
		return "full repository permissions"
	}
}

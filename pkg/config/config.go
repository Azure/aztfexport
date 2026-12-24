package config

import (
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"time"

	"github.com/Azure/aztfexport/internal/tfaddr"
	"github.com/Azure/aztfexport/pkg/telemetry"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/magodo/armid"
	"github.com/magodo/terraform-client-go/tfclient"
	"github.com/zclconf/go-cty/cty"
)

type ImportItem struct {
	// Azure resource Id
	AzureResourceID armid.ResourceId

	// The TF resource id
	TFResourceId string

	// Whether this azure resource failed to import into terraform (this might due to the TFResourceType doesn't match the resource)
	ImportError error

	// The terraform resource
	TFAddr tfaddr.TFAddr
}

type ImportCallback func(startTime time.Time, item ImportItem)

type OutputFileNames struct {
	// The filename for the generated "terraform.tf" (default)
	TerraformFileName string
	// The filename for the generated "provider.tf" (default)
	ProviderFileName string
	// The filename for the generated "main.tf" (default)
	MainFileName string
	// The filename for the generated "import.tf" (default)
	ImportBlockFileName string
}

// ConfigMode controls how aggressively the generated Terraform configuration
// trims properties read back from the resource state.
type ConfigMode string

const (
	// ConfigModeMinimal generates the smallest possible config by removing
	// zero values, schema defaults, and Optional+Computed
	// attributes/blocks.
	ConfigModeMinimal ConfigMode = "minimal"

	// ConfigModeLossless keeps Optional+Computed attributes/blocks (so the
	// generated config matches the live state), while still removing schema
	// defaults and (for SDKv2 providers) zero values that can be safely
	// dropped without changing semantics.
	ConfigModeLossless ConfigMode = "lossless"

	// ConfigModeFull keeps every property, including zero values, schema
	// defaults, and Optional+Computed attributes/blocks.
	ConfigModeFull ConfigMode = "full"
)

type CommonConfig struct {
	Logger *slog.Logger
	// AuthConfig specifies the authentication config for provider
	// This doesn't impact the auth of the tool itself (e.g. listing resources), which is controlled by AzureSDKCredential field.
	AuthConfig AuthConfig
	// SubscriptionId specifies the user's Azure subscription id.
	SubscriptionId string
	// AzureSDKCredential specifies the Azure SDK token credential
	AzureSDKCredential azcore.TokenCredential
	// AzureSDKClientOption specifies the Azure SDK client option
	AzureSDKClientOption arm.ClientOptions
	// OutputDir specifies the Terraform working directory import resources and generate TF configs.
	OutputDir string
	// OutputFileNames specifies the output terraform filenames
	OutputFileNames OutputFileNames
	// ProviderVersion specifies the provider version used for importing. If this is not set, it will use `{azurerm|azapi}.ProviderSchemaInfo.Version` for importing in order to be consistent with tfadd.
	ProviderVersion string
	// DevProvider specifies whether users have configured the `dev_overrides` for the provider, which then uses a development provider built locally rather than using a version pinned provider from official Terraform registry.
	// Meanwhile, it will also avoid running `terraform init` during `Init()` for the import directories to avoid caculating the provider hash and populating the lock file (See: https://developer.hashicorp.com/terraform/language/files/dependency-lock). Though the init for the output directory is still needed for initializing the backend.
	DevProvider bool
	// ProviderName specifies the provider Name, which is either "azurerm" or "azapi.
	ProviderName string
	// ContinueOnError specifies whether continue the progress even hit an import error.
	ContinueOnError bool
	// BackendType specifies the Terraform backend type.
	BackendType string
	// BackendConfig specifies an array of Terraform backend configs.
	BackendConfig []string
	// ProviderConfig specifies key value pairs that will be expanded to the terraform-provider-{azurerm|azapi} settings (e.g. `azurerm {}` block)
	// Currently, only the attributes (rather than blocks) are supported.
	// This is not used directly by aztfexport as the provider configs can be set by environment variable already.
	// While it is useful for module users that want support multi-users scenarios in one process (in which case changing env vars affect the whole process).
	ProviderConfig map[string]cty.Value
	// ConfigMode controls how aggressively the generated TF config is trimmed. Defaults to ConfigModeMinimal.
	ConfigMode ConfigMode
	// MaskSensitive specifies whether to mask sensitive attributes when generating TF configs.
	MaskSensitive bool
	// Parallelism specifies the parallelism for the process
	Parallelism int
	// PreImportHook is called before each resource is imported during ParallelImport
	PreImportHook ImportCallback
	// PostImportHook is called after each resource is imported during ParallelImport
	PostImportHook ImportCallback
	// ModulePath specifies the path of the module (e.g. "module1.module2") where the resources will be imported and config generated.
	// Note that only modules whose "source" is local path is supported. By default, it is the root module.
	ModulePath string
	// HCLOnly is a strange field, which is only used internally by aztfexport to indicate whether to remove other files other than TF config at the end.
	// External Go modules should just ignore it.
	HCLOnly bool
	// TFClient is the terraform-client-go client used to replace terraform binary for importing resources.
	// This can only be used together with HCLOnly as tfclient can't replace terraform for state file management.
	TFClient tfclient.Client
	// TelemetryClient is a client to send telemetry
	TelemetryClient telemetry.Client
	// GenerateImportBlock controls whether the export process ends up with a import.tf file that contains the "import" blocks
	GenerateImportBlock bool
	// Azure resource ID patterns (regexp, case insensitive) to exclude
	ExcludeAzureResources []string
	// Terrraform resource types to exclude
	ExcludeTerraformResources []string
}

type Config struct {
	CommonConfig

	// Exactly one of below is specified

	// ResourceIds specifies the list of Azure resource ids, this indicates the resource mode.
	ResourceIds []string
	// ResourceGroupName specifies the name of the resource group, this indicates the resource group mode.
	ResourceGroupName string
	// ARGPredicate specifies the ARG where predicate, this indicates the query mode.
	ARGPredicate string
	// MappingFile specifies the path of mapping file, this indicates the map file mode.
	MappingFile string

	/////////////////////////
	// Scope: rg, res (multi), query

	// ResourceNamePattern specifies the resource name pattern.
	//
	// The pattern supports at most one index character, either '*' or '+'
	// (exclusively):
	//   '*'            - expands to an incremental index (starting from 2) only when the
	//                    same name is shared by more than one resource. Otherwise, it
	//                    expands to an empty string
	//   '+'            - always expands to an incremental index, starting from 1
	// If none is specified, a '+' is implicitly appended at the end of the pattern.
	//
	// The pattern also supports the following per-resource placeholders, expanded
	// based on the parsed Azure resource id and the recommended TF resource type:
	//   {type}         - last Azure resource type segment, snake_cased (e.g. "virtual_machines")
	//   {rp}           - Azure resource provider namespace, snake_cased (e.g. "microsoft_compute")
	//   {name}         - last name segment of the Azure resource id
	//   {root_scope}   - the root scope of the resource (e.g. resource group name)
	//
	// Each expanded value is sanitized to be a valid Terraform identifier.
	ResourceNamePattern string

	// IncludeExtensions specifies the set of extension resource types to include for the exported resources.
	// Supported values are defined in the meta package (e.g. "role-assignments").
	IncludeExtensions []string

	// IncludeManagedResource specifies whether to allow service team/3rd party managed resources to be exported
	IncludeManagedResource bool

	/////////////////////////
	// Scope: res (single)

	// TFResourceName specifies the TF resource name
	TFResourceName string
	// TFResourceName specifies the TF resource type (if empty, will try to deduce the type)
	TFResourceType string

	/////////////////////////
	// Scope: res, query

	// RecursiveQuery specifies whether to recursively list the child/proxy resources of the ARG resulted or user specified resource list
	RecursiveQuery bool

	// IncludeResourceGroup specifies whether to include the resource groups that the exported resources belong to
	IncludeResourceGroup bool

	/////////////////////////
	// Scope: query

	// ARGTable specifies the ARG table name, which defaults to the "Resources" table
	ARGTable string
	// ARGAuthorizationScopeFilter specifies the AuthorizationScopeFilter parameter. Possible values are: "AtScopeAndBelow", "AtScopeAndAbove", "AtScopeAboveAndBelow" and "AtScopeExact"
	ARGAuthorizationScopeFilter string
}

var sensitiveProviderConfigKeys = map[string]struct{}{
	"client_secret":               {},
	"client_certificate":          {},
	"client_certificate_password": {},
	"oidc_request_token":          {},
	"oidc_request_url":            {},
	"oidc_token":                  {},
}

func (c CommonConfig) redacted() CommonConfig {
	r := c
	r.AuthConfig = c.AuthConfig.redacted()
	if len(c.BackendConfig) > 0 {
		redacted := make([]string, len(c.BackendConfig))
		for i := range c.BackendConfig {
			redacted[i] = redactedPlaceholder
		}
		r.BackendConfig = redacted
	}
	if len(c.ProviderConfig) > 0 {
		redacted := make(map[string]cty.Value, len(c.ProviderConfig))
		for k, v := range c.ProviderConfig {
			if _, sensitive := sensitiveProviderConfigKeys[k]; sensitive {
				redacted[k] = cty.StringVal(redactedPlaceholder)
				continue
			}
			redacted[k] = v
		}
		r.ProviderConfig = redacted
	}
	return r
}

// GoString implements fmt.GoStringer to redact sensitive backend, provider, and auth fields in %#v output.
func (c CommonConfig) GoString() string {
	type commonConfigAlias CommonConfig
	s := fmt.Sprintf("%#v", commonConfigAlias(c.redacted()))
	return "config.CommonConfig" + strings.TrimPrefix(s, "config.commonConfigAlias")
}

// String implements fmt.Stringer to redact sensitive backend, provider, and auth fields in %v/%s output.
func (c CommonConfig) String() string {
	type commonConfigAlias CommonConfig
	return fmt.Sprintf("%+v", commonConfigAlias(c.redacted()))
}

func (c Config) format(goSyntax bool) string {
	v := reflect.ValueOf(c)
	t := v.Type()
	var b strings.Builder
	if goSyntax {
		b.WriteString("config.Config{")
	} else {
		b.WriteByte('{')
	}
	written := 0
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		if written > 0 {
			if goSyntax {
				b.WriteString(", ")
			} else {
				b.WriteByte(' ')
			}
		}
		fval := v.Field(i).Interface()
		if goSyntax {
			fmt.Fprintf(&b, "%s:%#v", field.Name, fval)
		} else {
			fmt.Fprintf(&b, "%s:%+v", field.Name, fval)
		}
		written++
	}
	b.WriteByte('}')
	return b.String()
}

// GoString implements fmt.GoStringer to redact embedded CommonConfig secrets while preserving Config fields in %#v output.
func (c Config) GoString() string {
	return c.format(true)
}

// String implements fmt.Stringer to redact embedded CommonConfig secrets while preserving Config fields in %v/%s output.
func (c Config) String() string {
	return c.format(false)
}

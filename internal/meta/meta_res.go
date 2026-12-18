package meta

import (
	"context"
	"fmt"

	"github.com/Azure/aztfexport/internal/resourceset"
	"github.com/Azure/aztfexport/internal/tfaddr"
	"github.com/Azure/aztfexport/pkg/config"
	"github.com/magodo/armid"
	"github.com/magodo/azlist/azlist"
	"github.com/magodo/aztft/aztft"
)

type MetaResource struct {
	baseMeta
	AzureIds             []armid.ResourceId
	ResourceName         string
	ResourceType         string
	resourceNameExpander *nameExpander

	includeExtensions      []string
	includeManagedResource bool
	includeResourceGroup   bool
	recursive              bool
}

func NewMetaResource(cfg config.Config) (*MetaResource, error) {
	cfg.Logger.Info("New resource meta")
	baseMeta, err := NewBaseMeta(cfg.CommonConfig)
	if err != nil {
		return nil, err
	}

	var ids []armid.ResourceId

	for _, id := range cfg.ResourceIds {
		id, err := armid.ParseResourceId(id)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	if cfg.TFResourceName != "" && !tfaddr.ValidIdentifier(cfg.TFResourceName) {
		return nil, fmt.Errorf("invalid terraform resource name %q: must be a valid HCL identifier", cfg.TFResourceName)
	}
	if cfg.TFResourceType != "" && !tfaddr.ValidIdentifier(cfg.TFResourceType) {
		return nil, fmt.Errorf("invalid terraform resource type %q: must be a valid HCL identifier", cfg.TFResourceType)
	}

	meta := &MetaResource{
		baseMeta:               *baseMeta,
		AzureIds:               ids,
		ResourceName:           cfg.TFResourceName,
		ResourceType:           cfg.TFResourceType,
		recursive:              cfg.RecursiveQuery,
		includeExtensions:      cfg.IncludeExtensions,
		includeManagedResource: cfg.IncludeManagedResource,
		includeResourceGroup:   cfg.IncludeResourceGroup,
	}

	meta.resourceNameExpander = newNameExpander(cfg.ResourceNamePattern)

	return meta, nil
}

func (meta MetaResource) ScopeName() string {
	if len(meta.AzureIds) == 1 {
		return meta.AzureIds[0].String()
	} else {
		return meta.AzureIds[0].String() + " and more..."
	}
}

func (meta *MetaResource) ListResource(ctx context.Context) (ImportList, error) {
	var rl []resourceset.AzureResource
	for _, id := range meta.AzureIds {
		rl = append(rl, resourceset.AzureResource{Id: id})
	}

	rl, err := meta.listByIds(ctx, rl)
	if err != nil {
		return nil, fmt.Errorf("listing resources: %v", err)
	}

	meta.Logger().Debug("Azure Resource set map to TF resource set")
	rset := &resourceset.AzureResourceSet{Resources: rl}
	var tfl []resourceset.TFResource
	if meta.useAzAPI() {
		tfl = rset.ToTFAzAPIResources()
	} else {
		tfl = rset.ToTFAzureRMResources(meta.Logger(), meta.parallelism, meta.azureSDKCred, meta.azureSDKClientOpt)
	}

	// Split the specified resources and the property-liked/associated resources
	var tfrl, tfpl []resourceset.TFResource
	for _, tfres := range tfl {
		rmap := map[string]bool{}
		for _, r := range rl {
			rmap[r.Id.String()] = true
		}
		if rmap[tfres.AzureId.String()] {
			tfrl = append(tfrl, tfres)
		} else {
			tfpl = append(tfpl, tfres)
		}
	}

	var l ImportList

	// The ResourceName and ResourceType are only honored for single non-role-assignment-resource
	if len(tfrl) == 1 {
		res := tfrl[0]

		// Honor the ResourceName
		name := meta.ResourceName
		if name == "" {
			name = meta.resourceNameExpander.Expand(res)
		}

		// Honor the ResourceType
		tftype := res.TFType
		tfid := res.TFId
		if meta.ResourceType != "" && meta.ResourceType != res.TFType {
			// res.TFType can be either empty (if aztft failed to query), or not.
			// If the user has specified a different type, then use it.
			tftype = meta.ResourceType

			// Also use this resource type to requery its resource id.
			var err error
			tfid, err = aztft.QueryId(res.AzureId.String(), meta.ResourceType,
				&aztft.APIOption{
					Cred:         meta.azureSDKCred,
					ClientOption: meta.azureSDKClientOpt,
				})
			if err != nil {
				return nil, err
			}
		}

		tfAddr := tfaddr.TFAddr{
			Type: tftype,
			Name: name,
		}

		item := ImportItem{
			AzureResourceID: res.AzureId,
			TFResourceId:    tfid,
			TFAddr:          tfAddr,
			TFAddrCache:     tfAddr,
		}
		l = append(l, item)
	} else {
		l = append(l, meta.toImportList(tfrl)...)
	}
	l = append(l, meta.toImportList(tfpl)...)

	l = meta.excludeImportList(l)
	return l, nil
}

func (meta MetaResource) toImportList(rl []resourceset.TFResource) ImportList {
	var l ImportList
	for _, res := range rl {
		tfAddr := tfaddr.TFAddr{
			Type: "",
			Name: meta.resourceNameExpander.Expand(res),
		}
		item := ImportItem{
			AzureResourceID: res.AzureId,
			TFResourceId:    res.TFId,
			TFAddr:          tfAddr,
			TFAddrCache:     tfAddr,
		}
		if res.TFType != "" {
			item.TFAddr.Type = res.TFType
			item.TFAddrCache.Type = res.TFType
			item.Recommendations = []string{res.TFType}
			item.IsRecommended = true
		}

		l = append(l, item)
	}
	return l
}

func (meta MetaResource) listByIds(ctx context.Context, resources []resourceset.AzureResource) ([]resourceset.AzureResource, error) {
	// In case only the specified resource ids are to list, no need to call azlist as the resource ids are already provided.
	// This avoids the case that the schema in azlist is a bit behind, causing failed to find the API version for reading each resource.
	if !meta.recursive && len(meta.includeExtensions) == 0 && !meta.includeManagedResource && !meta.includeResourceGroup {
		var rl []resourceset.AzureResource
		for _, r := range resources {
			res := resourceset.AzureResource{
				Id: r.Id,
			}
			rl = append(rl, res)
		}
		return rl, nil
	}

	opt := azlist.Option{
		Logger:                 meta.logger.WithGroup("azlist"),
		SubscriptionId:         meta.subscriptionId,
		Cred:                   meta.azureSDKCred,
		ClientOpt:              meta.azureSDKClientOpt,
		Parallelism:            meta.parallelism,
		ExtensionResourceTypes: extBuilder{includeExtensions: meta.includeExtensions}.Build(),
		IncludeManaged:         meta.includeManagedResource,
		IncludeResourceGroup:   meta.includeResourceGroup,
		Recursive:              meta.recursive,
	}

	lister, err := azlist.NewLister(opt)
	if err != nil {
		return nil, fmt.Errorf("building azlister for listing resources: %v", err)
	}

	var ids []string
	for _, r := range resources {
		ids = append(ids, r.Id.String())
	}
	result, err := lister.ListByIds(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("azlist listing resources by ids: %w", err)
	}

	var rl []resourceset.AzureResource
	for _, res := range result.Resources {
		res := resourceset.AzureResource{
			Id: res.Id,
		}
		rl = append(rl, res)
	}

	return rl, nil
}

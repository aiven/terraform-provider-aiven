package main

import (
	"cmp"
	"path/filepath"
	"slices"

	"github.com/dave/jennifer/jen"
)

func genEntityProvider(file *jen.File, entity entityType, definitions []*Definition) {
	title := entity.Title()
	values := make(jen.Dict)
	for _, def := range definitions {
		if entity.IsDataSource() && def.Datasource == nil || entity == resourceType && def.Resource == nil {
			continue
		}

		if def.ClientHandler == "" {
			continue
		}

		// The Terraform half of a service package is its tf subpackage, which a "<name>tf" alias tells from the others.
		p := def.Import() + "/" + tfDir
		file.ImportAlias(p, filepath.Base(def.Import())+tfDir)
		c := jen.Qual(adapterPackage, "NewLazy"+title).Call(jen.Qual(p, title+optionsSuffix))
		values[jen.Lit(def.typeName)] = c
	}

	entityPkg := entity.Import(entityPackage)
	returnType := jen.Map(jen.String()).Func().Params().Qual(entityPkg, title)
	file.
		Func().Id(title + "s").Params().
		Add(returnType.Clone()).
		Block(jen.Return(returnType.Clone().Values(values))).Line()
}

// genRegistry renders registry.Resources: the neutral resources and data sources of the service packages.
func genRegistry(definitions []*Definition) *jen.File {
	type entry struct {
		typeName string
		kind     int // The resource goes before the data source of the same type
		code     jen.Code
	}

	var entries []entry
	file := newFile(registryFilePkg)
	for _, def := range definitions {
		file.ImportName(def.Import(), filepath.Base(def.Import()))
		for kind, entity := range listEntityTypes() {
			if entity.IsDataSource() && def.Datasource == nil || entity.isResource() && def.Resource == nil {
				continue
			}
			entries = append(entries, entry{
				typeName: def.typeName,
				kind:     kind,
				code:     jen.Qual(def.Import(), entity.Title()),
			})
		}
	}

	slices.SortFunc(entries, func(a, b entry) int {
		return cmp.Or(
			cmp.Compare(a.typeName, b.typeName),
			cmp.Compare(a.kind, b.kind),
		)
	})

	items := make([]jen.Code, len(entries))
	for i, e := range entries {
		items[i] = e.code
	}

	list := jen.Index().Op("*").Qual(protocorePackage, "Resource")
	file.Comment("Resources returns every tool-neutral resource and data source, sorted by type name.")
	file.
		Func().Id("Resources").Params().
		Add(list.Clone()).
		Block(jen.Return(list.Clone().Custom(multilineValues(), items...)))
	return file
}

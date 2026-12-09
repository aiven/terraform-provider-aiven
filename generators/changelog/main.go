package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/sdkprovider/provider"
	cl "github.com/aiven/terraform-provider-aiven/tools/changelog"
)

type flags struct {
	save         bool
	diff         bool
	schemaFile   string
	changelogDir string
	fragmentPath string
	summaryFile  string
	format       bool
}

func main() {
	if err := exec(); err != nil {
		log.Fatal(err)
	}
}

func exec() error {
	if err := checkBetaMode(); err != nil {
		return err
	}

	flags, err := parseFlags()
	if err != nil {
		return err
	}

	if flags.format {
		paths, err := filepath.Glob(filepath.Join(flags.changelogDir, "*.md"))
		if err != nil {
			return err
		}
		for _, path := range paths {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			s, err := cl.FormatFragment(string(b))
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte(s), info.Mode()); err != nil {
				return err
			}
		}
		return nil
	}

	sdkProvider, err := loadSDKProvider()
	if err != nil {
		return fmt.Errorf("failed to load SDK provider: %w", err)
	}

	pluginProvider, err := loadPluginProvider()
	if err != nil {
		return fmt.Errorf("failed to load Plugin Framework provider: %w", err)
	}

	sdkMap, err := fromProvider(sdkProvider)
	if err != nil {
		return fmt.Errorf("failed to process SDK provider schema: %w", err)
	}

	pluginMap, err := fromPluginFrameworkProvider(pluginProvider)
	if err != nil {
		return fmt.Errorf("failed to process Plugin Framework provider schema: %w", err)
	}

	newMap := mergeItemMaps(sdkMap, pluginMap)

	if flags.save {
		return saveSchema(flags.schemaFile, newMap)
	}

	return processDiff(flags, newMap)
}

func checkBetaMode() error {
	if !util.IsBeta() {
		return fmt.Errorf("please enable beta mode, i.e. set %s=1", util.AivenEnableBeta)
	}
	return nil
}

func parseFlags() (*flags, error) {
	f := &flags{}
	flag.BoolVar(&f.save, "save", false, "output current schema")
	flag.BoolVar(&f.diff, "diff", false, "compare current schema with imported schema")
	flag.StringVar(&f.schemaFile, "schema", "", "schema file path (for save/diff)")
	flag.StringVar(&f.changelogDir, "dir", cl.Dir, "changelog fragments directory")
	flag.StringVar(&f.fragmentPath, "fragment", "", "changelog fragment file path (for -diff)")
	flag.StringVar(&f.summaryFile, "summary", "", "summary output file path (with -diff)")
	flag.BoolVar(&f.format, "format", false, "format all changelog fragments in -dir")
	flag.Parse()

	actions := []bool{f.format, f.save, f.diff}
	if lo.Count(actions, true) != 1 {
		return nil, fmt.Errorf("exactly one of --format, --save, or --diff must be set")
	}

	if f.diff && f.schemaFile == "" {
		return nil, fmt.Errorf("schema file path is required when using --diff")
	}

	// The release reads only -dir/*.md.
	if f.fragmentPath != "" && (filepath.Dir(filepath.Clean(f.fragmentPath)) != filepath.Clean(f.changelogDir) ||
		filepath.Ext(f.fragmentPath) != ".md") {
		return nil, fmt.Errorf("fragment %q must be a .md file directly in %q", f.fragmentPath, f.changelogDir)
	}

	return f, nil
}

func loadSDKProvider() (*schema.Provider, error) {
	p, err := provider.Provider("dev")
	if err != nil {
		return nil, err
	}
	return p, nil
}

func loadPluginProvider() (*plugin.AivenProvider, error) {
	p := plugin.New("dev")
	return p.(*plugin.AivenProvider), nil
}

func saveSchema(filePath string, schema ItemMap) error {
	if filePath == "" {
		return json.NewEncoder(os.Stdout).Encode(&schema)
	}

	f, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create schema file: %w", err)
	}
	defer f.Close()

	encoder := json.NewEncoder(f)
	encoder.SetIndent("", "  ")
	return encoder.Encode(&schema)
}

func processDiff(flags *flags, newMap ItemMap) error {
	oldMap, err := loadSchemaFile(flags.schemaFile)
	if err != nil {
		return err
	}

	entries, err := diffItemMaps(oldMap, newMap)
	if err != nil {
		return fmt.Errorf("failed to generate diff: %w", err)
	}

	if flags.summaryFile != "" {
		if err := writeSummary(flags.summaryFile, entries); err != nil {
			return err
		}
	}

	if flags.fragmentPath == "" {
		return printChangelog(entries)
	}

	if len(entries) == 0 {
		return nil
	}

	b, err := os.ReadFile(flags.fragmentPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s, err := cl.FormatFragment(string(b), entries...)
	if err != nil {
		return fmt.Errorf("%s: %w", flags.fragmentPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(flags.fragmentPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(flags.fragmentPath, []byte(s), 0o644)
}

func loadSchemaFile(path string) (ItemMap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open schema file: %w", err)
	}
	defer f.Close()

	var oldMap ItemMap
	if err := json.NewDecoder(f).Decode(&oldMap); err != nil {
		return nil, fmt.Errorf("failed to parse schema file: %w", err)
	}

	return oldMap, nil
}

func printChangelog(entries []cl.GeneratedEntry) error {
	d := entriesToDraft(entries)
	fmt.Println(cl.RenderSections(d))
	return nil
}

func writeSummary(path string, entries []cl.GeneratedEntry) error {
	d := entriesToDraft(entries)
	text := cl.RenderSections(d)
	return os.WriteFile(path, []byte(text), 0o644)
}

func entriesToDraft(entries []cl.GeneratedEntry) *cl.Draft {
	d := &cl.Draft{}
	cl.MergeGenerated(d, entries)
	return d
}

func fromProvider(p *schema.Provider) (ItemMap, error) {
	sourceMaps := map[RootKind]map[string]*schema.Resource{
		ResourceRootKind:   p.ResourcesMap,
		DataSourceRootKind: p.DataSourcesMap,
	}

	items := make(ItemMap)
	for kind, m := range sourceMaps {
		items[kind] = make(map[string]*Item)
		for name, r := range m {
			res := &Item{
				Name:        name,
				Root:        name,
				Path:        name,
				Kind:        kind,
				Description: r.Description,
				Type:        schema.TypeList,
			}
			for k, v := range r.Schema {
				walked := walkSchema(k, v, res)
				for i := range walked {
					item := walked[i]
					items[kind][item.Path] = item
				}
			}
		}
	}
	return items, nil
}

func mergeItemMaps(sdkMap, pluginMap ItemMap) ItemMap {
	merged := make(ItemMap)

	merged[ResourceRootKind] = make(map[string]*Item)
	merged[DataSourceRootKind] = make(map[string]*Item)

	for kind, items := range sdkMap {
		maps.Copy(merged[kind], items)
	}

	for kind, items := range pluginMap {
		maps.Copy(merged[kind], items)
	}

	return merged
}

func walkSchema(name string, this *schema.Schema, parent *Item) []*Item {
	item := &Item{
		Name:        name,
		Root:        parent.Root,
		Path:        fmt.Sprintf("%s.%s", parent.Path, name),
		Kind:        parent.Kind,
		ForceNew:    this.ForceNew,
		Optional:    this.Optional,
		Sensitive:   this.Sensitive,
		MaxItems:    this.MaxItems,
		Description: this.Description,
		Deprecated:  this.Deprecated,
		Type:        this.Type,
	}

	items := []*Item{item}

	switch elem := this.Elem.(type) {
	case *schema.Schema:
		item.ElementType = elem.Type
	case *schema.Resource:
		for k, child := range elem.Schema {
			items = append(items, walkSchema(k, child, item)...)
		}
	}

	return items
}

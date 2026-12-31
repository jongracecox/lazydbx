package resources

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jongracecox/lazydbx/internal/dbx"
	"github.com/jongracecox/lazydbx/internal/resource"
	"github.com/jongracecox/lazydbx/internal/ui/view"
)

// previewLimit caps table preview queries.
const previewLimit = 200

var tableCols = []resource.ColSpec[dbx.Table]{
	{Column: resource.Column{Title: "NAME"}, Extract: func(t dbx.Table) string { return t.Name }},
	{Column: resource.Column{Title: "TYPE", Width: 16}, Extract: func(t dbx.Table) string { return t.Type }},
	{Column: resource.Column{Title: "FORMAT", Width: 10}, Extract: func(t dbx.Table) string { return t.Format }},
	{Column: resource.Column{Title: "OWNER", Width: 28, Wide: true}, Extract: func(t dbx.Table) string { return t.Owner }},
	{Column: resource.Column{Title: "UPDATED", Width: 18}, Extract: func(t dbx.Table) string { return relTime(t.UpdatedAt) }},
}

// TablesDef browses tables within a schema.
type TablesDef struct{}

func (TablesDef) Name() string                { return "tables" }
func (TablesDef) Aliases() []string           { return []string{"table", "tbl"} }
func (TablesDef) Args() []string              { return []string{"catalog", "schema"} }
func (TablesDef) Columns() []resource.Column  { return resource.Cols(tableCols) }
func (TablesDef) PollInterval() time.Duration { return 30 * time.Second }
func (TablesDef) Child() string               { return "columns" }

func (TablesDef) ChildScope(parent resource.Scope, row resource.Row) resource.Scope {
	return parent.Merge("table", row.ID)
}

func (TablesDef) Actions() []resource.Action {
	return []resource.Action{
		{
			Key:      "x",
			Name:     "query",
			NeedsRow: true,
			Run: func(_ context.Context, c *dbx.Clients, scope resource.Scope, row resource.Row) any {
				return view.OpenSQLMsg{
					Query:   previewQuery(scope, row.ID),
					Execute: false,
					Web:     tableSampleDataLink(c.Profile().Host, scope["catalog"], scope["schema"], row.ID),
				}
			},
		},
	}
}

// Tabs implements resource.Tabber: the tab names EnterMsg produces, in order.
func (TablesDef) Tabs() []string { return []string{"columns", "data", "details", "properties"} }

// tableSummary is the details tab's payload: the table's own fields plus where
// it lives and how much it holds. The columns list and the properties map have
// their own tabs, so they are deliberately left out — the details tab stays a
// screenful rather than a thousand-line dump.
type tableSummary struct {
	Catalog    string `yaml:"catalog" json:"catalog"`
	Schema     string `yaml:"schema" json:"schema"`
	dbx.Table  `yaml:",inline" json:"table"`
	Columns    int `yaml:"columns" json:"columns"`
	Properties int `yaml:"properties" json:"properties"`
}

// EnterMsg implements resource.Opener: Enter opens the tabbed table view
// (columns │ data │ details) instead of a plain child drill-down.
func (TablesDef) EnterMsg(c *dbx.Clients, scope resource.Scope, row resource.Row) any {
	catalog, schema, table := scope["catalog"], scope["schema"], row.ID
	host := c.Profile().Host
	return view.OpenTabsMsg{
		Title: table,
		// Every tab links to the table's Catalog Explorer page; the data tab
		// overrides that with the Sample Data tab of the same page.
		Web: tableLink(host, catalog, schema, table),
		Tabs: []view.TabSpec{
			{Name: "columns", Browse: &view.BrowseTabSpec{Resource: "columns", Scope: scope.Merge("table", table)}},
			{
				Name: "data",
				SQL:  &view.SQLTabSpec{Query: previewQuery(scope, table), Execute: true},
				Web:  tableSampleDataLink(host, catalog, schema, table),
			},
			{Name: "details", Detail: func(ctx context.Context) (any, error) {
				dao, err := c.Tables()
				if err != nil {
					return nil, err
				}
				detail, err := dao.Get(ctx, catalog, schema, table)
				if err != nil {
					return nil, err
				}
				return tableSummary{
					Catalog:    catalog,
					Schema:     schema,
					Table:      detail.Table,
					Columns:    len(detail.Columns),
					Properties: len(detail.Properties),
				}, nil
			}},
			{Name: "properties", Tree: &view.TreeTabSpec{
				Fetch: func(ctx context.Context) ([]view.TreeNode, error) {
					dao, err := c.Tables()
					if err != nil {
						return nil, err
					}
					detail, err := dao.Get(ctx, catalog, schema, table)
					if err != nil {
						return nil, err
					}
					return propTree(detail.Properties), nil
				},
			}},
		},
	}
}

// previewQuery builds the SELECT for a table, backtick-quoting identifiers.
func previewQuery(scope resource.Scope, table string) string {
	return fmt.Sprintf("SELECT * FROM %s.%s.%s LIMIT %d",
		quoteIdent(scope["catalog"]), quoteIdent(scope["schema"]), quoteIdent(table), previewLimit)
}

// quoteIdent backtick-quotes a SQL identifier, doubling any backtick inside it.
func quoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func (TablesDef) List(ctx context.Context, c *dbx.Clients, scope resource.Scope) ([]resource.Row, error) {
	dao, err := c.Tables()
	if err != nil {
		return nil, err
	}
	items, err := dao.List(ctx, scope["catalog"], scope["schema"])
	if err != nil {
		return nil, err
	}
	return resource.BuildRows(items, func(t dbx.Table) string { return t.Name }, tableCols), nil
}

// Describe fetches the full table detail (columns, properties).
func (TablesDef) Describe(ctx context.Context, c *dbx.Clients, scope resource.Scope, row resource.Row) (any, error) {
	dao, err := c.Tables()
	if err != nil {
		return nil, err
	}
	return dao.Get(ctx, scope["catalog"], scope["schema"], row.ID)
}

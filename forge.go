package forge

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Entry struct {
	ID           int
	Path         string
	Type         string
	Archived     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	HasThumbnail bool
	Property     map[string]*Property
}

func (e *Entry) Name() string {
	return filepath.Base(e.Path)
}

func (e *Entry) MarshalJSON() ([]byte, error) {
	m := struct {
		Path         string
		Name         string
		Type         string
		Archived     bool
		CreatedAt    string
		UpdatedAt    string
		HasThumbnail bool
		Property     map[string]*Property
	}{
		Path:         e.Path,
		Name:         e.Name(),
		Type:         e.Type,
		Archived:     e.Archived,
		CreatedAt:    e.CreatedAt.Format(time.RFC3339),
		UpdatedAt:    e.UpdatedAt.Format(time.RFC3339),
		HasThumbnail: e.HasThumbnail,
		Property:     e.Property,
	}
	return json.Marshal(m)
}

// EntryFinder has the conditions for finding entries.
// A nil field is not a condition.
// Paths, ParentPaths, AncestorPaths, and Types find nothing when they are empty
// but not nil.
type EntryFinder struct {
	ID            *int
	ParentPath    *string
	ParentPaths   []string
	AncestorPath  *string
	AncestorPaths []string
	ChildPath     *string
	Path          *string
	Paths         []string
	Types         []string
	Properties    []string // Load only these properties when set.
	Archived      bool     // Find archived entries too. When not set, FindEntries follows the user setting.
}

type EntrySearcher struct {
	SearchRoot string
	Keywords   []string
}

type EntryTypeUpdater struct {
	ID   int
	Name *string
}

// Status indicates a status in an entry type.
// Its color should be a valid css color.
type Status struct {
	Name  string
	Color string
}

// Default is a property, environ, access or sub-entry defined for an entry type.
// An entry of the type gets it automatically.
type Default struct {
	ID        int
	EntryType string
	Category  string
	Name      string
	Type      string
	Value     string
}

type DefaultFinder struct {
	EntryType *string
	Category  *string
	Name      *string
}

type DefaultUpdater struct {
	EntryType string
	Category  string
	Name      string
	NewName   *string
	Type      *string
	Value     *string
}

// Global is similar to Default in the sense that it is tied to an EntryType.
// But it isn't created for each entry, so an entry cannot override it.
type Global struct {
	ID        int
	EntryType string
	Name      string
	Type      string
	Value     string
}

type GlobalFinder struct {
	EntryType *string
	Name      *string
}

type GlobalUpdater struct {
	EntryType string
	Name      string
	Type      *string
	Value     *string
}

type Thumbnail struct {
	ID        int
	EntryPath string
	Data      []byte
	// Tiny is a jpeg of Data fitting in 192x108. Old thumbnails do not have it.
	Tiny []byte
}

type ThumbnailFinder struct {
	EntryPath *string
}

type ThumbnailUpdater struct {
	EntryPath string
	Data      []byte
	Tiny      []byte
}

// Property can be either a normal property or an environment.
type Property struct {
	ID         int
	EntryPath  string
	Name       string
	Type       string
	Eval       string
	Value      string
	ValueError error
	RawValue   string
	UpdatedAt  time.Time
}

func (p *Property) MarshalJSON() ([]byte, error) {
	m := struct {
		Path      string
		Name      string
		Type      string
		Eval      string
		Value     string
		RawValue  string
		UpdatedAt string
	}{
		Path:      p.EntryPath, // TODO: change to EntryPath like Property itself
		Name:      p.Name,
		Type:      p.Type,
		Eval:      p.Eval,
		Value:     p.Value,
		RawValue:  p.RawValue,
		UpdatedAt: p.UpdatedAt.Format(time.RFC3339),
	}
	return json.Marshal(m)
}

func CompareProperty(t string, a, b string) int {
	cmp := 0
	switch t {
	case "int":
		ia, erra := strconv.Atoi(a)
		ib, errb := strconv.Atoi(b)
		// show the error value first
		if erra != nil {
			cmp--
		}
		if errb != nil {
			cmp++
		}
		if cmp != 0 {
			return cmp
		}
		if ia < ib {
			cmp = -1
		} else if ia > ib {
			cmp = 1
		}
	default:
		cmp = strings.Compare(a, b)
	}
	return cmp
}

type PropertyFinder struct {
	EntryID   *int
	EntryIDs  []int
	EntryPath *string
	Name      *string
	Names     []string
	DefaultID *int
	// Materialized limits results to properties stored as rows.
	Materialized bool
}

type PropertyUpdater struct {
	EntryPath string
	Name      string
	Value     *string
}

func PropertyTypes() []string {
	return []string{
		"text",
		// sort by name except text
		"date",
		"entry_path",
		"entry_name",
		"int",
		"timecode",
		"user",
	}
}

func AccessorTypes() []string {
	return []string{
		"user",
		"group",
	}
}

// Accessor is either a user or a group, that can be specified in the access control list of an entry.
type Accessor struct {
	ID       int
	IsGroup  bool
	Name     string
	Called   string
	Disabled bool
}

type Access struct {
	ID        int
	EntryPath string
	Name      string
	Type      string // 'user' or 'group'. Don't need to fill this when adding Access.
	Value     string
	Eval      string
	RawValue  int
	UpdatedAt time.Time
}

func (p *Access) MarshalJSON() ([]byte, error) {
	m := struct {
		Path      string
		Name      string
		Type      string
		Value     string
		Eval      string
		RawValue  string
		UpdatedAt time.Time
	}{
		Path:      p.EntryPath,
		Name:      p.Name,
		Type:      p.Type,
		Value:     p.Value,
		Eval:      p.Eval,
		RawValue:  p.Value,
		UpdatedAt: p.UpdatedAt,
	}
	return json.Marshal(m)
}

type AccessFinder struct {
	EntryPath *string
	Name      *string
}

type AccessUpdater struct {
	EntryPath string
	Name      string
	Value     *string
}

type Log struct {
	ID        int
	ContextID string
	EntryPath string
	User      string
	Action    string
	Category  string
	Name      string
	Type      string
	Value     string
	When      time.Time
}

// AssignedChangeFinder finds the changes by others on the entries
// assigned to the user.
type AssignedChangeFinder struct {
	User        string
	Ancestors   bool
	Descendants bool
	// Names are the property and environ names to show; empty shows all.
	Names []string
	// ByName sorts the entries by path instead of by their latest change.
	// Changes always go together by entry.
	ByName bool
	// Reverse flips the order of the entries: oldest first, or Z to A.
	Reverse bool
	// After is the last log not to show, the seen mark when the page
	// opened.
	After int
	// Days is how many days back changes go; zero goes back as far as it
	// can.
	Days int
	// Until is the last log to show, so the list does not shift with new
	// changes; zero shows up to the latest.
	Until int
}

// AssignedPage is what the assigned page shows.
type AssignedPage struct {
	Changes []*Change
	// Names are the sorted names of all changes found, also the ones the
	// finder's names leave out.
	Names []string
	// Found is how many entries have changes, also the ones with no change of
	// the finder's names.
	Found int
	// Cut tells whether changes older than the time window were left out.
	Cut bool
}

// Change is a log with the value right before it.
// Before is empty for logs that keep only the changed lines, like tags.
type Change struct {
	*Log
	Before string
	// UserCalled is how the user who changed it is called.
	UserCalled string
}

func (l *Log) String() string {
	s := fmt.Sprintf("%v: %v %v %v: %v", l.When, l.User, l.Action, l.Category, l.Name)
	if l.Value != "" {
		s += fmt.Sprintf(" = %v", l.Value)
	}
	return s
}

type LogFinder struct {
	ContextID *string
	EntryPath *string
	Category  *string
	Name      *string
}

// Reverter selects the changes of a context to revert.
// An empty EntryPath selects every change of the context.
type Reverter struct {
	ContextID string
	EntryPath string
	Category  string
	Name      string
}

// RevertResult tells what a revert has changed.
type RevertResult struct {
	Paths []string
	Names []string
}

type User struct {
	ID       int
	Name     string
	Called   string
	Disabled bool
}

type UserFinder struct {
	ID       *int
	Name     *string
	Called   *string
	Disabled *bool
}

type UserUpdater struct {
	Name     string
	Called   *string
	Disabled *bool
}

type UserSetting struct {
	ID                          int
	User                        string
	EntryPageHideSideMenu       bool
	EntryPageSelectedCategory   string
	EntryPageShowHiddenProperty string
	EntryPageExpandProperty     bool
	EntryPageSearchEntryType    string
	EntryPageSortProperty       map[string]string
	PickedProperty              map[string]string
	PickedPropertyInputSize     [2]int
	QuickSearches               []StringKV
	PinnedPaths                 []string
	RecentPaths                 []string
	ProgramsInUse               []string
	UpdateMarkerLasts           int
	SearchView                  string
	EntryGroupBy                string
	CopyPathRemap               string
	ShowArchived                bool
}

type UserSettingFinder struct {
	User *string
}

type UserSettingUpdater struct {
	User  string
	Key   string
	Value any
}

// UserDataSection includes some or all user data in a section.
// Unlike UserSetting, it can have arbitrary sections and data.
// Parsing the data is left to the clients.
// Disabled is filled only when found with WithDisabled.
type UserDataSection struct {
	Section  string
	Data     map[string]string
	Disabled map[string]bool `json:"-"`
}

// UserDataFinder finds user data.
// Off keys are left out unless WithDisabled is set.
type UserDataFinder struct {
	User         string
	Section      *string
	Key          *string
	WithDisabled bool
}

type StringKV struct {
	K string
	V string
}

type Group struct {
	ID     int
	Name   string
	Called string
}

type GroupFinder struct {
	Name   *string
	Called *string
}

type GroupUpdater struct {
	Name    string
	NewName *string
	Called  *string
}

type Member struct {
	Group  string
	Member string
}

type MemberFinder struct {
	Group  string
	Member *string
}

type QuickSearchArranger struct {
	KV       StringKV
	Index    int
	Override bool
}

type StringSliceArranger struct {
	Value string
	Index int
}

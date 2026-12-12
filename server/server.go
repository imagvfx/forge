package server

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"image"
	"image/png"
	"sort"
	"strings"

	"github.com/imagvfx/forge"
	"github.com/imagvfx/forge/service/sqlite"
	"golang.org/x/image/draw"
)

type Server struct {
	db  *sql.DB
	cfg *forge.Config
}

func NewServer(db *sql.DB, cfg *forge.Config) *Server {
	s := &Server{
		db:  db,
		cfg: cfg,
	}
	return s
}

func (s *Server) GetEntry(ctx context.Context, path string) (*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	ent, err := sqlite.GetEntry(s.db, ctx, path)
	if err != nil {
		return nil, err
	}
	return ent, nil
}

// HasThumbnails reports whether the entry of each path has a thumbnail.
func (s *Server) HasThumbnails(ctx context.Context, paths []string) (map[string]bool, error) {
	return sqlite.HasThumbnails(s.db, ctx, paths)
}

func (s *Server) FindEntries(ctx context.Context, find forge.EntryFinder) ([]*forge.Entry, error) {
	return sqlite.FindEntries(s.db, ctx, find)
}

func (s *Server) SubEntries(ctx context.Context, path string) ([]*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	ents, err := sqlite.FindEntries(s.db, ctx, forge.EntryFinder{
		ParentPath: &path,
	})
	if err != nil {
		return nil, err
	}
	return ents, nil
}

// ParentEntries returns parent entries from root to a given entry (but without the entry).
func (s *Server) ParentEntries(ctx context.Context, path string) ([]*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	ents, err := sqlite.FindEntries(s.db, ctx, forge.EntryFinder{
		ChildPath: &path,
	})
	sort.Slice(ents, func(i, j int) bool {
		return strings.Compare(ents[i].Path, ents[j].Path) < 0
	})
	if err != nil {
		return nil, err
	}
	return ents, nil
}

func (s *Server) SearchEntries(ctx context.Context, path, query string) ([]*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	ents, err := sqlite.SearchEntries(s.db, ctx, forge.EntrySearcher{
		SearchRoot: path,
		Keywords:   strings.Fields(query),
	})
	if err != nil {
		return nil, err
	}
	return ents, nil
}

func (s *Server) SearchEntriesByPropertyValues(ctx context.Context, path, prop string, vals []string) ([]*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	ents, err := sqlite.SearchEntriesByPropertyValues(s.db, ctx, path, prop, vals)
	if err != nil {
		return nil, err
	}
	return ents, nil
}

func (s *Server) CountAllSubEntries(ctx context.Context, path string) (int, error) {
	if path == "" {
		return 0, fmt.Errorf("entry path not specified")
	}
	return sqlite.CountAllSubEntries(s.db, ctx, path)
}

func (s *Server) AddEntry(ctx context.Context, path, typ string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	e := &forge.Entry{
		Path: path,
		Type: typ,
	}
	err := sqlite.AddEntry(s.db, ctx, e)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) RenameEntry(ctx context.Context, path, newName string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	if newName == "" {
		return fmt.Errorf("new entry name not specified")
	}
	err := sqlite.RenameEntry(s.db, ctx, path, newName)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) ArchiveEntry(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	err := sqlite.ArchiveEntry(s.db, ctx, path)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UnarchiveEntry(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	err := sqlite.UnarchiveEntry(s.db, ctx, path)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteEntry(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	err := sqlite.DeleteEntry(s.db, ctx, path)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteEntryRecursive(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	err := sqlite.DeleteEntryRecursive(s.db, ctx, path)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) FindEntryTypes(ctx context.Context) ([]string, error) {
	names, err := sqlite.FindEntryTypes(s.db, ctx)
	if err != nil {
		return nil, err
	}
	return names, nil
}

func (s *Server) FindBaseEntryTypes(ctx context.Context) ([]string, error) {
	names, err := sqlite.FindBaseEntryTypes(s.db, ctx)
	if err != nil {
		return nil, err
	}
	return names, nil
}

func (s *Server) FindOverrideEntryTypes(ctx context.Context) ([]string, error) {
	names, err := sqlite.FindOverrideEntryTypes(s.db, ctx)
	if err != nil {
		return nil, err
	}
	return names, nil
}

func (s *Server) AddEntryType(ctx context.Context, name string) error {
	if name == "" {
		return fmt.Errorf("entry type name not specified")
	}
	err := sqlite.AddEntryType(s.db, ctx, name)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) RenameEntryType(ctx context.Context, name, newName string) error {
	if name == "" {
		return fmt.Errorf("current entry type name not specified")
	}
	if newName == "" {
		return fmt.Errorf("new entry type name not specified")
	}
	err := sqlite.RenameEntryType(s.db, ctx, name, newName)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteEntryType(ctx context.Context, name string) error {
	if name == "" {
		return fmt.Errorf("entry type name not specified")
	}
	err := sqlite.DeleteEntryType(s.db, ctx, name)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) Defaults(ctx context.Context, entType string) ([]*forge.Default, error) {
	if entType == "" {
		return nil, fmt.Errorf("entry type name not specified")
	}
	defaults, err := sqlite.FindDefaults(s.db, ctx, forge.DefaultFinder{EntryType: &entType})
	if err != nil {
		return nil, err
	}
	return defaults, nil
}

func (s *Server) AddDefault(ctx context.Context, entType, ctg, name, typ, value string) error {
	if entType == "" {
		return fmt.Errorf("default entry type not specified")
	}
	if ctg == "" {
		return fmt.Errorf("default category not specified")
	}
	if name == "" {
		return fmt.Errorf("default name not specified")
	}
	if typ == "" {
		return fmt.Errorf("default type not specified")
	}
	d := &forge.Default{
		EntryType: entType,
		Category:  ctg,
		Name:      name,
		Type:      typ,
		Value:     value,
	}
	err := sqlite.AddDefault(s.db, ctx, d)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateDefault(ctx context.Context, entType, ctg, name string, newName, typ, value *string) error {
	if entType == "" {
		return fmt.Errorf("default entry type not specified")
	}
	if ctg == "" {
		return fmt.Errorf("default category not specified")
	}
	if name == "" {
		return fmt.Errorf("default name not specified")
	}
	upd := forge.DefaultUpdater{
		EntryType: entType,
		Category:  ctg,
		Name:      name,
		NewName:   newName,
		Type:      typ,
		Value:     value,
	}
	err := sqlite.UpdateDefault(s.db, ctx, upd)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteDefault(ctx context.Context, entType, ctg, name string) error {
	if entType == "" {
		return fmt.Errorf("default entry type not specified")
	}
	if ctg == "" {
		return fmt.Errorf("default category not specified")
	}
	if name == "" {
		return fmt.Errorf("default name not specified")
	}
	err := sqlite.DeleteDefault(s.db, ctx, entType, ctg, name)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) Globals(ctx context.Context, entType string) ([]*forge.Global, error) {
	if entType == "" {
		return nil, fmt.Errorf("entry type name not specified")
	}
	globals, err := sqlite.FindGlobals(s.db, ctx, forge.GlobalFinder{EntryType: &entType})
	if err != nil {
		return nil, err
	}
	return globals, nil
}

func (s *Server) GetGlobal(ctx context.Context, entType, name string) (*forge.Global, error) {
	if entType == "" {
		return nil, fmt.Errorf("entry type name not specified")
	}
	g, err := sqlite.GetGlobal(s.db, ctx, entType, name)
	if err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Server) AddGlobal(ctx context.Context, entType, name, typ, value string) error {
	if entType == "" {
		return fmt.Errorf("global entry type not specified")
	}
	if name == "" {
		return fmt.Errorf("global name not specified")
	}
	if typ == "" {
		return fmt.Errorf("global type not specified")
	}
	sg := &forge.Global{
		EntryType: entType,
		Name:      name,
		Type:      typ,
		Value:     value,
	}
	err := sqlite.AddGlobal(s.db, ctx, sg)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateGlobal(ctx context.Context, entType, name, typ, value string) error {
	if entType == "" {
		return fmt.Errorf("global entry type not specified")
	}
	if name == "" {
		return fmt.Errorf("global name not specified")
	}
	if typ == "" {
		return fmt.Errorf("global type not specified")
	}
	upd := forge.GlobalUpdater{
		EntryType: entType,
		Name:      name,
		Type:      &typ,
		Value:     &value,
	}
	err := sqlite.UpdateGlobal(s.db, ctx, upd)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteGlobal(ctx context.Context, entType, name string) error {
	if entType == "" {
		return fmt.Errorf("global entry type not specified")
	}
	if name == "" {
		return fmt.Errorf("global name not specified")
	}
	err := sqlite.DeleteGlobal(s.db, ctx, entType, name)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) EntryProperties(ctx context.Context, path string) ([]*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	props, err := sqlite.EntryProperties(s.db, ctx, path)
	if err != nil {
		return nil, err
	}
	sort.Slice(props, func(i, j int) bool {
		return props[i].Name < props[j].Name
	})
	return props, nil
}

func (s *Server) GetProperty(ctx context.Context, path string, name string) (*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("property path not specified")
	}
	if name == "" {
		return nil, fmt.Errorf("property name not specified")
	}
	p, err := sqlite.GetProperty(s.db, ctx, path, name)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Server) UpdateProperty(ctx context.Context, path string, name, value string) error {
	if path == "" {
		return fmt.Errorf("property path not specified")
	}
	if name == "" {
		return fmt.Errorf("property name not specified")
	}
	err := sqlite.UpdateProperty(s.db, ctx, forge.PropertyUpdater{
		EntryPath: path,
		Name:      name,
		Value:     &value,
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateProperties(ctx context.Context, upds []forge.PropertyUpdater) error {
	// Note it directly uses UpdateProperty unlike others methods here.
	// I will change to use service instead of Server in the future.
	return sqlite.UpdateProperties(s.db, ctx, upds)
}

func (s *Server) EntryEnvirons(ctx context.Context, path string) ([]*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("environ path not specified")
	}
	envs, err := sqlite.EntryEnvirons(s.db, ctx, path)
	if err != nil {
		return nil, err
	}
	sort.Slice(envs, func(i, j int) bool {
		return envs[i].Name < envs[j].Name
	})
	return envs, nil
}

func (s *Server) GetEnvirons(ctx context.Context, path string) ([]*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("environ path not specified")
	}
	envs, err := sqlite.GetEnvirons(s.db, ctx, path)
	if err != nil {
		return nil, err
	}
	sort.Slice(envs, func(i, j int) bool {
		return envs[i].Name < envs[j].Name
	})
	return envs, nil
}

func (s *Server) EntryEnviron(ctx context.Context, path, name string) (*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("environ path not specified")
	}
	if name == "" {
		return nil, fmt.Errorf("environ name not specified")
	}
	e, err := sqlite.EntryEnviron(s.db, ctx, path, name)
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (s *Server) GetEnviron(ctx context.Context, path, name string) (*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("environ path not specified")
	}
	if name == "" {
		return nil, fmt.Errorf("environ name not specified")
	}
	e, err := sqlite.GetEnviron(s.db, ctx, path, name)
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (s *Server) AddEnviron(ctx context.Context, path string, name, typ, value string) error {
	if path == "" {
		return fmt.Errorf("environ path not specified")
	}
	if name == "" {
		return fmt.Errorf("environ name not specified")
	}
	if typ == "" {
		return fmt.Errorf("environ type not specified")
	}
	env := &forge.Property{
		EntryPath: path,
		Name:      name,
		Type:      typ,
		Value:     value,
	}
	err := sqlite.AddEnviron(s.db, ctx, env)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateEnviron(ctx context.Context, path string, name, value string) error {
	if path == "" {
		return fmt.Errorf("environ path not specified")
	}
	if name == "" {
		return fmt.Errorf("environ name not specified")
	}
	err := sqlite.UpdateEnviron(s.db, ctx, forge.PropertyUpdater{
		EntryPath: path,
		Name:      name,
		Value:     &value,
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteEnviron(ctx context.Context, path string, name string) error {
	if path == "" {
		return fmt.Errorf("environ path not specified")
	}
	if name == "" {
		return fmt.Errorf("environ name not specified")
	}
	err := sqlite.DeleteEnviron(s.db, ctx, path, name)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) EntryAccessList(ctx context.Context, path string) ([]*forge.Access, error) {
	if path == "" {
		return nil, fmt.Errorf("access control path not specified")
	}
	acls, err := sqlite.EntryAccessList(s.db, ctx, path)
	if err != nil {
		return nil, err
	}
	sort.Slice(acls, func(i, j int) bool {
		return acls[i].Name < acls[j].Name
	})
	return acls, nil
}

func (s *Server) GetAccessList(ctx context.Context, path string) ([]*forge.Access, error) {
	if path == "" {
		return nil, fmt.Errorf("access control path not specified")
	}
	acls, err := sqlite.GetAccessList(s.db, ctx, path)
	if err != nil {
		return nil, err
	}
	sort.Slice(acls, func(i, j int) bool {
		return acls[i].Name < acls[j].Name
	})
	return acls, nil
}

func (s *Server) EntryAccess(ctx context.Context, path, name string) (*forge.Access, error) {
	if path == "" {
		return nil, fmt.Errorf("access path not specified")
	}
	if name == "" {
		return nil, fmt.Errorf("access name not specified")
	}
	a, err := sqlite.EntryAccess(s.db, ctx, path, name)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Server) GetAccess(ctx context.Context, path string, accessor string) (*forge.Access, error) {
	if path == "" {
		return nil, fmt.Errorf("access control path not specified")
	}
	if accessor == "" {
		return nil, fmt.Errorf("accessor not specified")
	}
	acl, err := sqlite.GetAccess(s.db, ctx, path, accessor)
	if err != nil {
		return nil, err
	}
	return acl, nil
}

func (s *Server) AddAccess(ctx context.Context, path string, accessor, mode string) error {
	if path == "" {
		return fmt.Errorf("access control path not specified")
	}
	if accessor == "" {
		return fmt.Errorf("accessor not specified")
	}
	if mode == "" {
		return fmt.Errorf("access mode not specified")
	}
	switch mode {
	case "r":
	case "rw":
	default:
		return fmt.Errorf("unknown access type")
	}
	ac := &forge.Access{
		EntryPath: path,
		Name:      accessor,
		Value:     mode,
	}
	err := sqlite.AddAccess(s.db, ctx, ac)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateAccess(ctx context.Context, path, accessor, mode string) error {
	if path == "" {
		return fmt.Errorf("access control path not specified")
	}
	if accessor == "" {
		return fmt.Errorf("accessor not specified")
	}
	if mode == "" {
		return fmt.Errorf("access mode not specified")
	}
	switch mode {
	case "r":
	case "rw":
	default:
		return fmt.Errorf("unknown access type")
	}
	ac := forge.AccessUpdater{
		EntryPath: path,
		Name:      accessor,
		Value:     &mode,
	}
	err := sqlite.UpdateAccess(s.db, ctx, ac)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteAccess(ctx context.Context, path string, accessor string) error {
	if path == "" {
		return fmt.Errorf("access control path not specified")
	}
	if accessor == "" {
		return fmt.Errorf("accessor not specified")
	}
	err := sqlite.DeleteAccess(s.db, ctx, path, accessor)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) IsAdmin(ctx context.Context, user string) (bool, error) {
	if user == "" {
		return false, fmt.Errorf("user not specified")
	}
	admin, err := sqlite.IsAdmin(s.db, ctx, user)
	if err != nil {
		return false, err
	}
	return admin, nil
}

func (s *Server) EntryLogs(ctx context.Context, path string) ([]*forge.Log, error) {
	if path == "" {
		return nil, fmt.Errorf("log path not specified")
	}
	logs, err := sqlite.FindLogs(s.db, ctx, forge.LogFinder{
		EntryPath: &path,
	})
	if err != nil {
		return nil, err
	}
	return logs, nil
}

func (s *Server) GetLogs(ctx context.Context, path, ctg, name string) ([]*forge.Log, error) {
	if path == "" {
		return nil, fmt.Errorf("log path not specified")
	}
	if ctg == "" {
		return nil, fmt.Errorf("log ctg not specified")
	}
	if name == "" {
		return nil, fmt.Errorf("log name not specified")
	}
	logs, err := sqlite.GetLogs(s.db, ctx, path, ctg, name)
	if err != nil {
		return nil, err
	}
	return logs, nil
}

func (s *Server) AllUsers(ctx context.Context) ([]*forge.User, error) {
	users, err := sqlite.FindUsers(s.db, ctx, forge.UserFinder{})
	if err != nil {
		return nil, err
	}
	return users, nil
}

func (s *Server) ActiveUsers(ctx context.Context) ([]*forge.User, error) {
	disabled := false
	users, err := sqlite.FindUsers(s.db, ctx, forge.UserFinder{Disabled: &disabled})
	if err != nil {
		return nil, err
	}
	return users, nil
}

func (s *Server) DisabledUsers(ctx context.Context) ([]*forge.User, error) {
	disabled := true
	users, err := sqlite.FindUsers(s.db, ctx, forge.UserFinder{Disabled: &disabled})
	if err != nil {
		return nil, err
	}
	return users, nil
}

func (s *Server) GetUser(ctx context.Context, user string) (*forge.User, error) {
	if user == "" {
		return nil, fmt.Errorf("user not specified")
	}
	u, err := sqlite.GetUser(s.db, ctx, user)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Server) AddUser(ctx context.Context, u *forge.User) error {
	if u == nil {
		return fmt.Errorf("nil user")
	}
	if u.Name == "" {
		return fmt.Errorf("user not specified")
	}
	err := sqlite.AddUser(s.db, ctx, u)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateUserCalled(ctx context.Context, user, called string) error {
	if user == "" {
		return fmt.Errorf("user not specified")
	}
	err := sqlite.UpdateUser(s.db, ctx, forge.UserUpdater{
		Name:   user,
		Called: &called,
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateUserDisabled(ctx context.Context, user string, disabled bool) error {
	if user == "" {
		return fmt.Errorf("user not specified")
	}
	err := sqlite.UpdateUser(s.db, ctx, forge.UserUpdater{
		Name:     user,
		Disabled: &disabled,
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) GetUserSetting(ctx context.Context, user string) (*forge.UserSetting, error) {
	if user == "" {
		return nil, fmt.Errorf("user not specified")
	}
	us, err := sqlite.GetUserSetting(s.db, ctx, user)
	if err != nil {
		return nil, err
	}
	return us, nil
}

func (s *Server) UpdateUserSetting(ctx context.Context, user, key string, value any) error {
	upd := forge.UserSettingUpdater{
		User:  user,
		Key:   key,
		Value: value,
	}
	err := sqlite.UpdateUserSetting(s.db, ctx, upd)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) AddUserDataSection(ctx context.Context, user, section string) error {
	err := sqlite.AddUserDataSection(s.db, ctx, user, section)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) GetUserDataSection(ctx context.Context, user, section string) (*forge.UserDataSection, error) {
	sec, err := sqlite.GetUserDataSection(s.db, ctx, user, section)
	if err != nil {
		return nil, err
	}
	return sec, nil
}

func (s *Server) DeleteUserDataSection(ctx context.Context, user, section string) error {
	err := sqlite.DeleteUserDataSection(s.db, ctx, user, section)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) FindUserData(ctx context.Context, find forge.UserDataFinder) ([]*forge.UserDataSection, error) {
	data, err := sqlite.FindUserData(s.db, ctx, find)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (s *Server) GetUserData(ctx context.Context, user, section, key string) (string, error) {
	value, err := sqlite.GetUserData(s.db, ctx, user, section, key)
	if err != nil {
		return "", err
	}
	return value, nil
}

func (s *Server) SetUserData(ctx context.Context, user, section, key, value string) error {
	err := sqlite.SetUserData(s.db, ctx, user, section, key, value)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteUserData(ctx context.Context, user, section, key string) error {
	err := sqlite.DeleteUserData(s.db, ctx, user, section, key)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UserRead(ctx context.Context, path string) error {
	return sqlite.UserRead(s.db, ctx, path)
}

func (s *Server) UserWrite(ctx context.Context, path string) error {
	return sqlite.UserWrite(s.db, ctx, path)
}

func (s *Server) AllGroups(ctx context.Context) ([]*forge.Group, error) {
	groups, err := sqlite.FindGroups(s.db, ctx, forge.GroupFinder{})
	if err != nil {
		return nil, err
	}
	return groups, nil
}

func (s *Server) GetGroup(ctx context.Context, group string) (*forge.Group, error) {
	if group == "" {
		return nil, fmt.Errorf("group not specified")
	}
	groups, err := sqlite.FindGroups(s.db, ctx, forge.GroupFinder{Name: &group})
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("group not exist: %v", group)
	}
	g := groups[0]
	return g, nil
}

func (s *Server) AddGroup(ctx context.Context, g *forge.Group) error {
	if g == nil {
		return fmt.Errorf("nil group")
	}
	if g.Name == "" {
		return fmt.Errorf("group not specified")
	}
	sg := &forge.Group{
		Name:   g.Name,
		Called: g.Called,
	}
	err := sqlite.AddGroup(s.db, ctx, sg)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) RenameGroup(ctx context.Context, name string, newName string) error {
	if name == "" {
		return fmt.Errorf("name of group not specified")
	}
	if newName == "" {
		return fmt.Errorf("new name of group not specified")
	}
	g := forge.GroupUpdater{Name: name, NewName: &newName}
	err := sqlite.UpdateGroup(s.db, ctx, g)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) GroupMembers(ctx context.Context, group string) ([]*forge.Member, error) {
	if group == "" {
		return nil, fmt.Errorf("group not specified")
	}
	members, err := sqlite.FindGroupMembers(s.db, ctx, forge.MemberFinder{Group: group})
	if err != nil {
		return nil, err
	}
	return members, nil
}

func (s *Server) AddGroupMember(ctx context.Context, group, member string) error {
	if group == "" {
		return fmt.Errorf("group not specified")
	}
	if member == "" {
		return fmt.Errorf("member not specified")
	}
	m := &forge.Member{Group: group, Member: member}
	err := sqlite.AddGroupMember(s.db, ctx, m)
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteGroupMember(ctx context.Context, group, member string) error {
	if group == "" {
		return fmt.Errorf("group not specified")
	}
	if member == "" {
		return fmt.Errorf("member not specified")
	}
	err := sqlite.DeleteGroupMember(s.db, ctx, group, member)
	if err != nil {
		return err
	}
	return nil
}

// GetThumbnail gets a thumbnail image of a entry.
func (s *Server) GetThumbnail(ctx context.Context, path string) (*forge.Thumbnail, error) {
	if path == "" {
		return nil, fmt.Errorf("thumbnail path not specified")
	}
	thumb, err := sqlite.GetThumbnail(s.db, ctx, path)
	if err != nil {
		return nil, err
	}
	return thumb, nil
}

func thumbnailImage(img image.Image) image.Image {
	return resizeImage(img, 192, 108)
}

func resizeImage(img image.Image, width, height int) image.Image {
	thumb := image.NewRGBA(image.Rect(0, 0, width, height))
	thumbBounds := thumb.Bounds()
	imgWidth := float64(img.Bounds().Dx())
	imgHeight := float64(img.Bounds().Dy())
	xs := imgWidth / float64(width)
	ys := imgHeight / float64(height)
	if xs > ys {
		scaledHeight := int(imgHeight / xs)
		marginY := (height - scaledHeight) / 2
		thumbBounds.Min.Y += marginY
		thumbBounds.Max.Y -= marginY
	} else {
		scaledWidth := int(imgWidth / ys)
		marginX := (width - scaledWidth) / 2
		thumbBounds.Min.X += marginX
		thumbBounds.Max.X -= marginX
	}
	draw.CatmullRom.Scale(thumb, thumbBounds, img, img.Bounds(), draw.Over, nil)
	return thumb
}

// AddThumbnail adds a thumbnail image to a entry.
func (s *Server) AddThumbnail(ctx context.Context, path string, img image.Image) error {
	if path == "" {
		return fmt.Errorf("thumbnail path not specified")
	}
	if img == nil {
		return fmt.Errorf("thumbnail image not specified")
	}
	thumb := thumbnailImage(img)
	buf := new(bytes.Buffer)
	err := png.Encode(buf, thumb)
	if err != nil {
		return err
	}
	err = sqlite.AddThumbnail(s.db, ctx, &forge.Thumbnail{
		EntryPath: path,
		Data:      buf.Bytes(),
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) UpdateThumbnail(ctx context.Context, path string, img image.Image) error {
	if path == "" {
		return fmt.Errorf("thumbnail path not specified")
	}
	if img == nil {
		return fmt.Errorf("thumbnail image not specified")
	}
	thumb := thumbnailImage(img)
	buf := new(bytes.Buffer)
	err := png.Encode(buf, thumb)
	if err != nil {
		return err
	}
	err = sqlite.UpdateThumbnail(s.db, ctx, forge.ThumbnailUpdater{
		EntryPath: path,
		Data:      buf.Bytes(),
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Server) DeleteThumbnail(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("thumbnail path not specified")
	}
	err := sqlite.DeleteThumbnail(s.db, ctx, path)
	if err != nil {
		return err
	}
	return nil
}

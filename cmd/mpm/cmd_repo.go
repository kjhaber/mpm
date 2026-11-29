package main

import (
	"errors"
	"fmt"

	"github.com/kjhaber/mpm/internal/vault"
	"github.com/spf13/cobra"
)

func (a *app) repoCmd() *cobra.Command {
	repo := &cobra.Command{Use: "repo", Short: "Manage secret repositories"}

	var format string
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List repositories", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := a.format(format)
			if err != nil {
				return err
			}
			st, err := a.store()
			if err != nil {
				return err
			}
			names, err := st.List()
			if err != nil {
				return err
			}
			if f == "json" {
				if names == nil {
					names = []string{}
				}
				return printJSON(cmd.OutOrStdout(), names)
			}
			printLines(cmd.OutOrStdout(), names)
			return nil
		},
	}
	list.Flags().StringVar(&format, "format", "", "output format: text or json")

	var createName string
	create := &cobra.Command{
		Use: "create", Short: "Create a repository", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := vault.ValidateName(createName); err != nil {
				return err
			}
			st, err := a.store()
			if err != nil {
				return err
			}
			pw, err := a.passwords().GetNew(createName)
			if err != nil {
				return err
			}
			return st.Create(createName, pw)
		},
	}
	create.Flags().StringVar(&createName, "repo", "", "repository name")
	_ = create.MarkFlagRequired("repo")

	var showName, showFormat string
	show := &cobra.Command{
		Use: "show", Short: "Show a repository's fields and secret count", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := a.format(showFormat)
			if err != nil {
				return err
			}
			name, h, err := a.open(showName)
			if err != nil {
				return err
			}
			tid := a.touchIDEnabled(name)
			if f == "json" {
				return printJSON(cmd.OutOrStdout(), map[string]any{
					"name": name, "fields": h.Repo.Fields, "secrets": len(h.Repo.Secrets), "touchid": tid,
				})
			}
			w := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(w, "repo: %s\nsecrets: %d\ntouchid: %s\nfields:\n", name, len(h.Repo.Secrets), onOff(tid))
			for _, fld := range h.Repo.Fields {
				req, _ := h.Repo.GetAttrib(fld.Name, "required")
				pat, _ := h.Repo.GetAttrib(fld.Name, "pattern")
				_, _ = fmt.Fprintf(w, "  %s (required: %s, pattern: %s)\n", fld.Name, req, pat)
			}
			return nil
		},
	}
	show.Flags().StringVar(&showName, "repo", "", "repository name")
	show.Flags().StringVar(&showFormat, "format", "", "output format: text or json")

	var delName string
	del := &cobra.Command{
		Use: "delete", Aliases: []string{"rm"}, Short: "Delete an empty repository", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			name, err := a.repoName(delName)
			if err != nil {
				return err
			}
			st, err := a.store()
			if err != nil {
				return err
			}
			pw, err := a.passwords().Get(name)
			if err != nil {
				return err
			}
			if err := st.Delete(name, pw); err != nil {
				return a.rejected(name, err)
			}
			if k, err := a.unlocker(); err == nil {
				return k.Remove(name)
			}
			return nil
		},
	}
	del.Flags().StringVar(&delName, "repo", "", "repository name")
	_ = del.MarkFlagRequired("repo")

	var copyName, copyFrom string
	var include bool
	cp := &cobra.Command{
		Use: "copy", Short: "Copy a repository (fields, optionally secrets) under a new password", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			for _, n := range []string{copyFrom, copyName} {
				if err := vault.ValidateName(n); err != nil {
					return err
				}
			}
			st, err := a.store()
			if err != nil {
				return err
			}
			fromPw, err := a.passwords().Get(copyFrom)
			if err != nil {
				return err
			}
			toPw, err := a.passwords().GetNew(copyName)
			if err != nil {
				return err
			}
			return a.rejected(copyFrom, st.Copy(copyFrom, fromPw, copyName, toPw, include))
		},
	}
	cp.Flags().StringVar(&copyName, "repo", "", "name of the new repository")
	cp.Flags().StringVar(&copyFrom, "from", "", "name of the repository to copy")
	cp.Flags().BoolVar(&include, "include-secrets", false, "also copy secrets")
	_ = cp.MarkFlagRequired("repo")
	_ = cp.MarkFlagRequired("from")

	repo.AddCommand(list, create, show, del, cp, a.touchIDCmd())
	return repo
}

func (a *app) touchIDCmd() *cobra.Command {
	tid := &cobra.Command{Use: "touchid", Short: "Unlock a repository with Touch ID (macOS)"}

	var enableName string
	enable := &cobra.Command{
		Use: "enable", Short: "Store the repository password in the Keychain for Touch ID", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			name, err := a.repoName(enableName)
			if err != nil {
				return err
			}
			k, err := a.unlocker()
			if err != nil {
				return err
			}
			if !k.Available() {
				return errors.New("Touch ID is not available on this machine or build") //nolint:staticcheck // "Touch ID" is a proper noun
			}
			st, err := a.store()
			if err != nil {
				return err
			}
			pw, err := a.passwords().Typed(name)
			if err != nil {
				return err
			}
			if _, err := st.Open(name, pw); err != nil {
				return fmt.Errorf("repository %q: %w", name, err)
			}
			return k.Set(name, pw)
		},
	}
	enable.Flags().StringVar(&enableName, "repo", "", "repository name")

	var disableName string
	disable := &cobra.Command{
		Use: "disable", Short: "Remove the repository password from the Keychain", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			name, err := a.repoName(disableName)
			if err != nil {
				return err
			}
			k, err := a.unlocker()
			if err != nil {
				return err
			}
			return k.Remove(name)
		},
	}
	disable.Flags().StringVar(&disableName, "repo", "", "repository name")

	tid.AddCommand(enable, disable)
	return tid
}

// touchIDEnabled reports whether Touch ID unlock is set up for the repository.
func (a *app) touchIDEnabled(name string) bool {
	k, err := a.unlocker()
	return err == nil && k.Enabled(name)
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

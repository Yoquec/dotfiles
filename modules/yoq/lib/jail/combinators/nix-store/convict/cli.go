package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"text/template"
	"time"
)

// listing is what `list` shows of a store. Its fields are the ones a
// --format template refers to.
type listing struct {
	// How `remove` takes the store: <jail>/<key>.
	Store string
	Jail  string
	// The working directory the store belongs to.
	Directory string
	// "in use" by a running jail, "idle", or "orphaned": idle, and its
	// directory no longer exists.
	State string
	// The space it takes on disk, for people and for programs.
	Size      string
	SizeBytes int64
	// When a jail last launched with it, likewise.
	LastUsed   string
	LastUsedAt string
}

// What a table shows above each field.
var listingHeaders = map[string]string{
	"Store":      "STORE",
	"Jail":       "JAIL",
	"Directory":  "DIRECTORY",
	"State":      "STATE",
	"Size":       "SIZE",
	"SizeBytes":  "SIZE BYTES",
	"LastUsed":   "LAST USED",
	"LastUsedAt": "LAST USED AT",
}

const defaultListFormat = `table {{.Store}}\t{{.Size}}\t{{.LastUsed}}\t{{.State}}\t{{.Directory}}`

// defineList is `list`: it shows every store.
func defineList(flags *flag.FlagSet) func([]string) error {
	format := flags.String(
		"format",
		defaultListFormat,
		"How to print each store: a Go template, or json",
	)
	var quiet bool
	flags.BoolVar(&quiet, "quiet", false, "Print only the names of the stores")
	flags.BoolVar(&quiet, "q", false, "Print only the names of the stores")

	return func(args []string) error {
		if len(args) > 0 {
			return errors.New("list takes no arguments besides --format and --quiet")
		}
		stores, err := everyStore()
		if err != nil {
			return err
		}
		if quiet {
			// Only the names, which is also the quick way to get them:
			// nothing is measured.
			for _, s := range stores {
				fmt.Println(s.name())
			}
			return nil
		}
		listings := make([]listing, 0, len(stores))
		for _, s := range stores {
			listings = append(listings, s.listing())
		}
		return printListings(os.Stdout, *format, listings)
	}
}

// listFormats are the values of --format that have a name.
func listFormats() []candidate {
	return []candidate{{"json", "One object per line"}}
}

// storeNames are the stores there are, with the directory of each.
func storeNames() []candidate {
	stores, _ := everyStore()
	var names []candidate
	for _, s := range stores {
		names = append(names, candidate{s.name(), s.workspace()})
	}
	return names
}

func (s listedStore) listing() listing {
	directory := s.workspace()
	state := "idle"
	if s.inUse {
		state = "in use"
	} else if directory != "" {
		if _, err := os.Stat(directory); errors.Is(err, fs.ErrNotExist) {
			state = "orphaned"
		}
	}
	size, lastUsed := diskUsage(s.dir), s.lastUsed()
	return listing{
		Store:      s.name(),
		Jail:       s.jail,
		Directory:  directory,
		State:      state,
		Size:       formatSize(size),
		SizeBytes:  size,
		LastUsed:   formatAge(time.Since(lastUsed)),
		LastUsedAt: lastUsed.Format(time.RFC3339),
	}
}

// printListings prints one line per listing, the way docker's --format
// works: the format is a Go template over the listing's fields. Starting it
// with "table " adds a header and aligns the columns, which are separated by
// \t. The format "json" prints each listing as a JSON object.
func printListings(out io.Writer, format string, listings []listing) error {
	if format == "json" {
		format = "{{json .}}"
	}
	format, asTable := strings.CutPrefix(format, "table ")
	// Written between single quotes in a shell, these arrive spelled out.
	format = strings.NewReplacer(`\t`, "\t", `\n`, "\n").Replace(format)

	line, err := template.New("format").Funcs(template.FuncMap{
		"json": func(value any) (string, error) {
			encoded, err := json.Marshal(value)
			return string(encoded), err
		},
	}).Parse(format + "\n")
	if err != nil {
		return err
	}
	// A field that does not exist is reported before anything is printed.
	if err := line.Execute(io.Discard, listing{}); err != nil {
		return err
	}

	if asTable {
		table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		defer table.Flush()
		out = table
		if err := line.Execute(out, listingHeaders); err != nil {
			return err
		}
	}
	for _, row := range listings {
		if err := line.Execute(out, row); err != nil {
			return err
		}
	}
	return nil
}

// defineRemove is `remove`: it deletes the named stores, the unused ones or
// all of them. One that cannot be deleted does not stop the others.
func defineRemove(flags *flag.FlagSet) func([]string) error {
	all := flags.Bool("all", false, "Remove every store")
	unusedDays := flags.Float64("unused", 0, "Remove the stores not used for this many `days`")

	return func(named []string) error {
		unused := false
		flags.Visit(func(given *flag.Flag) { unused = unused || given.Name == "unused" })
		if !*all && !unused && len(named) == 0 {
			return errors.New("remove needs the stores to delete, --unused DAYS or --all")
		}
		if math.IsNaN(*unusedDays) || math.IsInf(*unusedDays, 0) || *unusedDays < 0 {
			return errors.New("--unused needs a number of days, zero or more")
		}
		return remove(named, *all, unused, *unusedDays)
	}
}

// remove deletes the named stores, plus every store if all, plus those not
// used for unusedDays days if unused.
func remove(named []string, all, unused bool, unusedDays float64) error {
	root, err := cacheRoot()
	if err != nil {
		return err
	}
	jails, err := listJails(root)
	if err != nil {
		return err
	}
	stores, err := everyStore()
	if err != nil {
		return err
	}
	byName := map[string]listedStore{}
	for _, s := range stores {
		byName[s.name()] = s
	}

	var chosen []listedStore
	for _, name := range named {
		s, ok := byName[name]
		if !ok {
			return fmt.Errorf("no store named %s", name)
		}
		chosen = append(chosen, s)
	}
	for _, s := range stores {
		// Compared in days: as a duration, a very large number of days
		// overflows and would match everything.
		if all || unused && time.Since(s.lastUsed()).Hours()/24 >= unusedDays {
			chosen = append(chosen, s)
		}
	}

	failed, skipped := 0, 0
	done := map[string]bool{}
	for _, s := range chosen {
		if done[s.name()] {
			continue
		}
		done[s.name()] = true

		var trash string
		err := underJailLock(filepath.Dir(s.dir), func() (err error) {
			trash, err = s.discard()
			return err
		})
		if err == nil {
			err = removeTree(trash)
		}
		switch {
		case errors.Is(err, errBusy):
			// Not among the names printed: those are the stores removed.
			fmt.Fprintf(os.Stderr, "convict: skipped %s: in use\n", s.name())
			skipped++
		case err != nil:
			fmt.Fprintf(os.Stderr, "convict: could not remove %s: %v\n", s.name(), err)
			failed++
		default:
			fmt.Printf("%s\n", s.name())
		}
	}

	// Finish what an earlier removal left behind.
	for _, jailDir := range jails {
		if err := emptyTrash(jailDir); err != nil {
			fmt.Fprintf(
				os.Stderr,
				"convict: could not delete what is left of removed stores: %v\n",
				err,
			)
			failed++
		}
	}

	switch {
	case failed > 0:
		return errors.New("some stores could not be deleted")
	case skipped > 0 && len(named) > 0:
		return errors.New("some stores are in use and were not removed")
	}
	return nil
}

// listedStore is a store along with whether a jail was using it when listed.
type listedStore struct {
	store
	inUse bool
}

// everyStore returns the stores of all jails.
func everyStore() ([]listedStore, error) {
	root, err := cacheRoot()
	if err != nil {
		return nil, err
	}
	jails, err := listJails(root)
	if err != nil {
		return nil, err
	}
	var all []listedStore
	for _, jailDir := range jails {
		// Asking whether a store is in use briefly takes its lock, which
		// must not coincide with a jail launching on it.
		err := underJailLock(jailDir, func() error {
			stores, err := listStores(jailDir)
			for _, s := range stores {
				all = append(all, listedStore{store: s, inUse: s.inUse()})
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}

func underJailLock(jailDir string, do func() error) error {
	guard, err := lockFile(filepath.Join(jailDir, lockName), true)
	if err != nil {
		return err
	}
	defer guard.Close()
	return do()
}

// diskUsage adds up the space a directory takes on disk. It is filled by a
// jailed program, so it is only measured: nothing in it is followed or read.
func diskUsage(dir string) int64 {
	var total int64
	filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			if stat, ok := info.Sys().(*syscall.Stat_t); ok {
				total += stat.Blocks * 512
			}
		}
		return nil
	})
	return total
}

func formatSize(bytes int64) string {
	const mb, gb = 1000 * 1000, 1000 * 1000 * 1000
	switch {
	case bytes >= gb:
		return fmt.Sprintf("%.1f GB", float64(bytes)/gb)
	case bytes >= mb:
		return fmt.Sprintf("%d MB", bytes/mb)
	default:
		return "<1 MB"
	}
}

func formatAge(age time.Duration) string {
	switch days := int(age.Hours() / 24); {
	case days <= 0:
		return "today"
	case days == 1:
		return "1 day ago"
	default:
		return fmt.Sprintf("%d days ago", days)
	}
}

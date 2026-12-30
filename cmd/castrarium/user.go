package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/config"
	"castrarium/internal/db"
	"castrarium/internal/store"
)

const userUsage = `usage:
  castrarium user set-password <email>    reset a local password (new password read from stdin)
  castrarium user create-owner <email>    create the first account when no media server is set up yet
                                          (only works while there are no users; password from stdin)

Pipe the password in, for example:
  echo 'a long password' | docker exec -i castrarium /castrarium user set-password me@example.com`

// runUser implements the "castrarium user" maintenance commands.
func runUser(args []string, in io.Reader, out io.Writer) int {
	if len(args) != 2 || (args[0] != "set-password" && args[0] != "create-owner") {
		fmt.Fprintln(out, userUsage)
		return 2
	}
	email := store.NormalizeEmail(args[1])
	pw, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintln(out, "could not read the password:", err)
		return 1
	}
	pw = strings.TrimRight(pw, "\r\n")
	if err := auth.CheckPolicy(pw); err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		fmt.Fprintln(out, "could not hash the password:", err)
		return 1
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(out, "postgres:", err)
		return 1
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		fmt.Fprintln(out, "migrate:", err)
		return 1
	}
	users := store.NewUsers(pool)

	switch args[0] {
	case "set-password":
		u, err := users.ByEmail(ctx, email)
		if err != nil {
			fmt.Fprintln(out, "no user with that email address")
			return 1
		}
		if err := users.SetPasswordHash(ctx, u.ID, hash); err != nil {
			fmt.Fprintln(out, "could not save:", err)
			return 1
		}
		fmt.Fprintf(out, "password set for %s\n", email)
	case "create-owner":
		if !strings.Contains(email, "@") {
			fmt.Fprintln(out, "a valid email address is required")
			return 1
		}
		_, err = users.CreateOwner(ctx, store.User{Email: email, PasswordHash: hash,
			UserType: store.UserTypeLocal, Permissions: int64(auth.Admin)})
		if errors.Is(err, store.ErrOwnerExists) {
			fmt.Fprintln(out, "users already exist; the owner can only be created on an empty system")
			return 1
		}
		if err != nil {
			fmt.Fprintln(out, "could not create the owner:", err)
			return 1
		}
		// Without a media server the wizard cannot finish, so mark the system initialised.
		if err := store.NewSettings(pool).SetInitialized(ctx, true); err != nil {
			fmt.Fprintln(out, "owner created but could not mark the system initialised:", err)
			return 1
		}
		fmt.Fprintf(out, "owner %s created\n", email)
	}
	return 0
}

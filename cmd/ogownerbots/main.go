package main

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strconv"
	"telesrv/internal/app/bots"
	"telesrv/internal/store/postgres"
)

func main() {
	ctx := context.Background()
	p, e := pgxpool.New(ctx, os.Getenv("OGDSN"))
	if e != nil {
		panic("pool")
	}
	defer p.Close()
	s := bots.NewService(postgres.NewUserStore(p), postgres.NewBotStore(p), nil)
	owner, err := strconv.ParseInt(os.Getenv("OG_OWNER_ID"), 10, 64)
	if err != nil || owner <= 0 {
		fmt.Fprintln(os.Stderr, "set a positive OG_OWNER_ID")
		os.Exit(2)
	}
	bs, e := s.ListOwnedBots(ctx, owner)
	if e != nil {
		fmt.Printf("list failed %T\n", e)
		os.Exit(1)
	}
	for _, b := range bs {
		fmt.Println(b.ID, b.Username)
	}
	if len(os.Args) != 4 {
		return
	}
	f, e := os.OpenFile(os.Args[3], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		panic("file")
	}
	defer f.Close()
	b, token, e := s.AdminCreateBot(ctx, owner, os.Args[1], os.Args[2])
	if e != nil {
		os.Remove(os.Args[3])
		fmt.Printf("create failed %T\n", e)
		os.Exit(1)
	}
	if _, e = f.WriteString(token); e != nil {
		panic("write")
	}
	fmt.Println("created", b.ID, b.Username)
}

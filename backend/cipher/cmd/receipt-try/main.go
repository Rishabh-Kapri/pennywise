// receipt-try reads receipts on your machine with the same reader, prompts and
// sums the app uses, and shows the split it would suggest.
//
//	go run ./cmd/receipt-try receipt.jpg
//	go run ./cmd/receipt-try -paid 1950 receipt.jpg       # check it against what you paid
//	go run ./cmd/receipt-try -pages page1.jpg page2.jpg   # pages of one receipt
//	go run ./cmd/receipt-try ~/receipts/*
//
// Categories come from a file with one "Name: what goes in it" a line. Only the
// Ollama server at -ollama is used. Nothing is stored and no budget is
// involved. The items are printed to your terminal.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	receiptAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm/providers"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
	"github.com/google/uuid"
)

const exampleCategories = `Groceries: food, drinks, cleaning supplies, toiletries and other things used up at home
Home: furniture, bedding, kitchen utensils and appliances
Health: medicines, supplements and doctor visits
Purchases: gadgets, tools, books and general shopping
Pets: food and care for pets
Clothing: clothes, shoes and accessories
Dining out: restaurants, cafes and takeaway`

func main() {
	url := flag.String("ollama", envOr("OLLAMA_URL", "http://192.168.1.34:11434"), "Ollama address")
	name := flag.String("model", "qwen3.5:9b", "Ollama model that can see pictures")
	list := flag.String("categories", "", "file with your categories; a made-up set when not given")
	paid := flag.Float64("paid", 0, "what you paid; the receipt's own total when not given")
	pages := flag.Bool("pages", false, "the files are pages of one receipt")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: receipt-try [flags] receipt.jpg|receipt.pdf ...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))

	text := exampleCategories
	if *list != "" {
		b, err := os.ReadFile(*list)
		check(err)
		text = string(b)
	}
	var categories []model.CategorySimplified
	names := map[uuid.UUID]string{}
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line == "" || line[0] == '#' {
			continue
		}
		title, about, _ := strings.Cut(line, ":")
		c := model.CategorySimplified{ID: uuid.New(), Name: strings.TrimSpace(title), Description: strings.TrimSpace(about)}
		categories, names[c.ID] = append(categories, c), c.Name
	}

	client, err := providers.NewUserOllamaClient(*url, "", http.DefaultClient, 0)
	check(err)
	reader := receiptAdapter.New(receiptAdapter.Config{
		Client: client, Provider: string(model.LLMProviderOllama), Model: *name, MaxTokens: 8192, CallTimeout: 5 * time.Minute,
	})

	receipts := [][]string{flag.Args()}
	if !*pages {
		receipts = nil
		for _, path := range flag.Args() {
			receipts = append(receipts, []string{path})
		}
	}
	for _, paths := range receipts {
		fmt.Printf("\n%s\n", filepath.Base(paths[0]))
		started := time.Now()
		if err := try(reader, paths, categories, names, *paid); err != nil {
			fmt.Printf("  failed: %v\n", err)
		}
		fmt.Printf("  took %.0fs\n", time.Since(started).Seconds())
	}
}

type reader interface {
	ReadReceipt(ctx context.Context, pages [][]byte) (model.Receipt, error)
	SortReceipt(ctx context.Context, r model.Receipt, categories []model.CategorySimplified, known []string) (model.Receipt, error)
}

func try(m reader, paths []string, categories []model.CategorySimplified, names map[uuid.UUID]string, paid float64) error {
	ctx := context.Background()
	files := make([][]byte, len(paths))
	for i, path := range paths {
		var err error
		if files[i], err = os.ReadFile(path); err != nil {
			return err
		}
	}
	pages, err := receiptAdapter.Renderer{}.Pages(ctx, files)
	if err != nil {
		return err
	}
	r, err := m.ReadReceipt(ctx, pages)
	if err != nil {
		return err
	}
	if r, err = m.SortReceipt(ctx, r, categories, nil); err != nil {
		return err
	}
	s := receipt.SuggestUnpaid(r)
	if paid != 0 {
		s = receipt.Suggest(r, paid)
	}
	fmt.Printf("  %s %s, total %.2f\n", s.Shop, s.Date, r.Total)
	for _, p := range s.Parts {
		fmt.Printf("  %-14s %10.2f\n", category(p.CategoryID, names), p.Amount)
		for _, it := range p.Items {
			fmt.Printf("      %-44.44s %10.2f\n", it.Name, it.Amount)
		}
	}
	if s.Shared != 0 {
		fmt.Printf("  charges and discounts shared over the parts: %.2f\n", s.Shared)
	}
	if s.Problem != "" {
		fmt.Printf("  no split: %s\n", s.Problem)
		for _, it := range s.Items {
			fmt.Printf("      %-44.44s %10.2f  %s\n", it.Name, it.Amount, category(it.CategoryID, names))
		}
		for _, e := range r.Extras {
			fmt.Printf("    + %-44.44s %10.2f\n", e.Name, e.Amount)
		}
	}
	return nil
}

func category(id *uuid.UUID, names map[uuid.UUID]string) string {
	if id == nil {
		return "you choose"
	}
	return names[*id]
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func cmdFolders(args []string) error {
	fs := flag.NewFlagSet("folders", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return err
	}
	client, bucket, err := s3client()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	fmt.Printf("bucket %s\nregion %s\n", bucket, os.Getenv("AWS_REGION"))
	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String("app/"),
		Body:          bytes.NewReader(nil),
		ContentLength: aws.Int64(0),
	})
	if err != nil {
		return fmt.Errorf("put app/: %w", err)
	}
	fmt.Println("app/")
	fmt.Println("ok")
	return nil
}

func cmdPrune(args []string) error {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	user := fs.String("user", "", "username viejo")
	student := fs.String("student", "", "student key viejo")
	if err := fs.Parse(args); err != nil {
		return err
	}
	owner := slug(*user)
	child := slug(*student)
	if owner == "" || child == "" {
		return fmt.Errorf("hacen falta -user y -student del árbol viejo")
	}
	client, bucket, err := s3client()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	fmt.Printf("bucket %s\nregion %s\n", bucket, os.Getenv("AWS_REGION"))
	prefixes := []string{
		"app/" + owner + "/" + child + "/",
		"users/profile/" + owner + "/",
	}
	var keys []string
	for _, prefix := range prefixes {
		found, listErr := listKeys(ctx, client, bucket, prefix)
		if listErr != nil {
			return listErr
		}
		for _, key := range found {
			if strings.HasPrefix(key, prefix) {
				keys = append(keys, key)
			}
		}
	}
	n, err := deleteKeys(ctx, client, bucket, keys)
	if err != nil {
		return err
	}
	fmt.Printf("deleted %d\n", n)
	fmt.Println("ok")
	return nil
}

func deleteKeys(ctx context.Context, client *s3.Client, bucket string, keys []string) (int, error) {
	jobs := make(chan string)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed error
	n := 0
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for key := range jobs {
				if err := deleteObject(ctx, client, bucket, key); err != nil {
					mu.Lock()
					if failed == nil {
						failed = fmt.Errorf("delete %s: %w", key, err)
					}
					mu.Unlock()
					continue
				}
				mu.Lock()
				n++
				mu.Unlock()
			}
		}()
	}
	for _, key := range keys {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return n, ctx.Err()
		case jobs <- key:
		}
	}
	close(jobs)
	wg.Wait()
	return n, failed
}

func listKeys(ctx context.Context, client *s3.Client, bucket, prefix string) ([]string, error) {
	var out []string
	var token *string
	for {
		page, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(bucket),
			Prefix:            aws.String(prefix),
			ContinuationToken: token,
		})
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", prefix, err)
		}
		for _, item := range page.Contents {
			if item.Key != nil && *item.Key != "" {
				out = append(out, *item.Key)
			}
		}
		if page.IsTruncated == nil || !*page.IsTruncated || page.NextContinuationToken == nil {
			return out, nil
		}
		token = page.NextContinuationToken
	}
}

package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const folderDays = 200
const folderWorkers = 8

func cmdFolders(args []string) error {
	fs := flag.NewFlagSet("folders", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	user := fs.String("user", "", "username")
	student := fs.String("student", "", "student key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	owner := slug(*user)
	child := slug(*student)
	if owner == "" || child == "" {
		return fmt.Errorf("hacen falta -user y -student")
	}
	client, bucket, err := s3client()
	if err != nil {
		return err
	}
	keys := folderKeys(owner, child)
	fmt.Printf("bucket %s\nregion %s\nprefixes %d\n", bucket, os.Getenv("AWS_REGION"), len(keys))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err = putPrefixes(ctx, client, bucket, keys); err != nil {
		return err
	}
	fmt.Printf("users/profile/%s/\n", owner)
	fmt.Printf("app/%s/%s/\n", owner, child)
	fmt.Println("ok")
	return nil
}

func folderKeys(owner, student string) []string {
	keys := []string{"users/profile/" + owner + "/"}
	sections := []string{"bib", "ide", "len", "mat", "cie", "eng", "ia"}
	for day := 1; day <= folderDays; day++ {
		week := (day-1)/5 + 1
		for _, section := range sections {
			keys = append(keys, fmt.Sprintf("app/%s/%s/%d/%d/%s/", owner, student, week, day, section))
		}
	}
	return keys
}

func putPrefixes(ctx context.Context, client *s3.Client, bucket string, keys []string) error {
	jobs := make(chan string)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed error
	for range folderWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for key := range jobs {
				_, err := client.PutObject(ctx, &s3.PutObjectInput{
					Bucket:        aws.String(bucket),
					Key:           aws.String(key),
					Body:          bytes.NewReader(nil),
					ContentLength: aws.Int64(0),
				})
				if err != nil {
					mu.Lock()
					if failed == nil {
						failed = fmt.Errorf("put %s: %w", key, err)
					}
					mu.Unlock()
				}
			}
		}()
	}
	for _, key := range keys {
		mu.Lock()
		done := failed != nil
		mu.Unlock()
		if done {
			break
		}
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return ctx.Err()
		case jobs <- key:
		}
	}
	close(jobs)
	wg.Wait()
	return failed
}

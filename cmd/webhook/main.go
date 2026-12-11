// Package main is the webhook command that forwards GitHub events to the queue.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"

	"gopkg.in/go-playground/webhooks.v5/github"
)

const (
	path = "/webhooks"
)

var project = flag.String("p", "chain33", "the github project name")

var safeNamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

func main() {
	flag.Parse()
	secret := os.Getenv("WEBHOOK_SECRET")
	if secret == "" {
		log.Fatal("WEBHOOK_SECRET environment variable is required")
	}
	hook, _ := github.New(github.Options.Secret(secret))
	qhook := make(chan interface{}, 64)
	http.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		// events that are not asked to be parsed are ignored
		payload, _ := hook.Parse(r, github.ReleaseEvent, github.PullRequestEvent)
		w.Header().Set("Content-type", "application/json")
		switch payload := payload.(type) {
		case github.ReleasePayload:
			// Do whatever you want from here...
			//fmt.Printf("%+v", release)
			w.WriteHeader(http.StatusOK)
			io.WriteString(w, `{"action":"release"}`)
			qhook <- payload
			return
		case github.PullRequestPayload:
			// Do whatever you want from here...
			//fmt.Printf("%+v", pullRequest)
			w.WriteHeader(http.StatusOK)
			io.WriteString(w, `{"action":"pullrequest"}`)
			qhook <- payload
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"action":"unknown request event"}`)
	})
	go webhooksProcess(qhook)
	http.ListenAndServe(":3000", nil)
}

func webhooksProcess(ch chan interface{}) {
	for payload := range ch {
		switch payload := payload.(type) {
		case github.ReleasePayload:
			break
		case github.PullRequestPayload:
			processGithubPL(payload)
		}
	}
}

func processGithubPL(payload github.PullRequestPayload) {
	gopath := os.Getenv("GOPATH")

	id := fmt.Sprintf("%d", payload.PullRequest.ID)
	user := payload.PullRequest.User.Login
	branch := payload.PullRequest.Head.Ref

	if !safeNamePattern.MatchString(user) {
		log.Println("rejected unsafe username:", user)
		return
	}
	if !safeNamePattern.MatchString(branch) {
		log.Println("rejected unsafe branch name:", branch)
		return
	}

	repo := "https://github.com/" + user + "/" + *project + ".git"
	gitpath := gopath + "/src/github.com/" + user + "/" + *project
	log.Println("git path", gitpath)
	cmd := exec.Command("rm", "-rf", gitpath)
	if err := cmd.Run(); err != nil {
		log.Println("rm -rf ", gitpath, err)
	}
	cmd = exec.Command("git", "clone", "--depth", "50", repo, gitpath)
	if err := cmd.Run(); err != nil {
		log.Println("run git", err)
	}
	cmd = exec.Command("make", "webhook")
	cmd.Dir = gitpath
	cmd.Env = append(os.Environ(),
		"ChangeID="+id,
		"name="+user,
		"b="+branch,
	)
	if err := cmd.Run(); err != nil {
		log.Println("run make webhook", err)
	}
}

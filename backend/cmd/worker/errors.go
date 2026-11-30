package main

import "errors"

var errMissingURL = errors.New("WORKER_DATABASE_URL is required")

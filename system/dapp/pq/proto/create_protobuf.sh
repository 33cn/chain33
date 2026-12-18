#!/bin/sh
protoc --go_out=../types --go_opt=paths=source_relative ./pq.proto --proto_path=.

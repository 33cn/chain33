#!/bin/bash
# shellcheck disable=SC2207
set +e

OP="${1}"
path="${2}"

function filterLinter() {
    # Convert package dirs to relative paths (., ./pkg, ...) for golangci-lint.
    ROOT=$(go list -m -f '{{.Dir}}')
    LINT_DIRS=$(go list -f '{{.Dir}}' ./... | grep -v snowman | while read -r d; do echo ".${d#"$ROOT"}"; done)
    # Capture stderr as well and check the exit status: a crashed linter or an unknown
    # flag is reported on stderr with a non-zero exit, and the old stdout-only check
    # turned that into a silent pass.
    res=$(
        golangci-lint run --no-config --issues-exit-code=1 --timeout=10m --disable-all \
            --enable=gofmt \
            --enable=gosimple \
            --enable=unconvert \
            --enable=goimports \
            --enable=misspell \
            --enable=unused \
            --enable=revive \
            --exclude=underscores \
            --exclude-use-default=false \
            $LINT_DIRS 2>&1
    )
    status=$?
    if [[ ${status} -ne 0 ]]; then
        echo -e "${res}"
        exit 1
    fi
    #	    --enable=staticcheck \
    #	    --enable=gocyclo \
    #	    --enable=staticcheck \
    #	    --enable=golint \
    #	    --enable=unused \
    #	    --enable=gotype \
    #	    --enable=gotypex \

    #    if [[ ${#res} -gt "0" ]]; then
    #        resNoSpace=$(echo "${res}" | tr ' ' '@')
    #        array=($(echo "${resNoSpace}" | tr '\n' '\n'))
    #        str=""
    #        for var in ${array[*]}; do
    #            if ! [[ $var =~ "underscores" ]]; then
    #                str="${str}""${var}""\\n"
    #            fi
    #        done
    #        res=""
    #        res=$(echo "${str}" | tr '@' ' ')
    #    fi
    if [[ ${#res} -gt "0" ]]; then
        echo -e "${res}"
        exit 1
    fi
}

function testLinter() {
    cd "${path}" >/dev/null || exit
    golangci-lint run --no-config --issues-exit-code=1 --timeout=2m --disable-all \
        --enable=gofmt \
        --enable=gosimple \
        --enable=unconvert \
        --enable=goimports \
        --enable=misspell \
        --enable=unused \
        --enable=revive \
        --exclude=underscores \
        --exclude-use-default=false

    cd - >/dev/null || exit
}

function main() {
    if [ "${OP}" == "filter" ]; then
        filterLinter
    elif [ "${OP}" == "test" ]; then
        testLinter
    fi
}

# run script
main

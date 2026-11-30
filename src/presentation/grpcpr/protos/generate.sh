#!/usr/bin/env bash
# Check for GOPATH existence
if [ -z "${GOPATH+x}" ]; then
  echo "GOPATH is not set"
  GOPATH=$(go env GOPATH)
  export GOPATH
  echo "GOPATH is now set to $GOPATH"
fi

if [[ ! -d $GOPATH/src/github.com/grpc ]]; then
  echo "You don't have the GRPC repository on your machine, so we are downloading that ..."
  mkdir $GOPATH/src/github.com/grpc -p
  git clone git@github.com:grpc/grpc.git $GOPATH/src/github.com/grpc/grpc
fi

protoc --proto_path=. -I $GOPATH/src/github.com/grpc/grpc/include/ --go_out=../pbs --go-grpc_out=require_unimplemented_servers=false:../pbs *.proto --experimental_allow_proto3_optional

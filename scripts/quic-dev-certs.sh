#!/bin/sh
set -eu
umask 077
dir=${1:-certs}
mkdir -- "$dir"
cd -- "$dir"

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
    -keyout ca.key -out ca.crt -days 30 -subj '/CN=QUIC demo CA' \
    -addext 'basicConstraints=critical,CA:TRUE,pathlen:0' \
    -addext 'keyUsage=critical,keyCertSign,cRLSign'

issue() {
    role=$1
    usage=$2
    openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
        -keyout "$role.key" -out "$role.csr" -subj "/CN=$role"
    openssl x509 -req -in "$role.csr" -CA ca.crt -CAkey ca.key -CAcreateserial \
        -out "$role.crt" -days 7 -extfile /dev/stdin <<EXT
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=$usage
subjectAltName=$3
EXT
}
issue server serverAuth 'DNS:localhost,IP:127.0.0.1,IP:::1'
issue client clientAuth 'DNS:quic-client'

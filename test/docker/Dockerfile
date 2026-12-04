# Linux build + test image for one architecture (amd64 or arm64).
# libprobeme comes in as a named build context; see scripts/docker-test.sh.
ARG GO_VERSION=1.23
FROM golang:${GO_VERSION}-bookworm

RUN apt-get update \
	&& apt-get install -y --no-install-recommends cmake pkg-config \
	&& rm -rf /var/lib/apt/lists/*

COPY --from=libprobeme . /src/libprobeme
RUN cmake -S /src/libprobeme -B /tmp/libprobeme -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=/usr/local \
	&& cmake --build /tmp/libprobeme -j"$(nproc)" \
	&& ctest --test-dir /tmp/libprobeme --output-on-failure \
	&& cmake --install /tmp/libprobeme \
	&& ldconfig

WORKDIR /src/mothership
COPY go.mod go.sum ./
RUN go mod download
COPY . .

CMD ["make", "test", "integration"]

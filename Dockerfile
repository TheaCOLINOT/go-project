FROM golang:1.27 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /server ./cmd/server && \
    CGO_ENABLED=0 go build -trimpath -o /healthcheck ./cmd/healthcheck

FROM build AS terminals
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/admin ./cmd/client ./cmd/init-admin ./cmd/ssh-admin ./cmd/ssh-client

FROM scratch AS api
COPY --from=build /server /server
COPY --from=build /healthcheck /healthcheck
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=3s --start-period=5s CMD ["/healthcheck"]
ENTRYPOINT ["/server"]

FROM api AS boutique
COPY --from=terminals /out/ /

FROM api AS server

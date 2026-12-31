FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /club . && mkdir /socket && chmod 700 /socket
FROM scratch
COPY --from=build /club /club
COPY --from=build --chown=65532:65532 /socket /run/club
COPY LICENSE /LICENSE
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=3s CMD ["/club","health"]
ENTRYPOINT ["/club"]

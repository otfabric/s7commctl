# ghcr.io/otfabric/s7commctl: the binary of a release and the licences, and nothing else of
# ours. "make image" and the release workflow put <arch>/s7commctl into the context.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
ARG TARGETARCH
COPY --chmod=0555 ${TARGETARCH}/s7commctl /s7commctl
COPY --chmod=0444 LICENSE THIRD_PARTY_NOTICES.md /licenses/
# In a container the loopback address reaches nobody. serve and its health check both take
# this, and serve still wants to know who may connect.
ENV S7COMMCTL_SERVE_LISTEN=0.0.0.0:1102
USER 65532:65532
EXPOSE 1102
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --start-interval=1s --retries=3 CMD ["/s7commctl", "serve", "--check"]
ENTRYPOINT ["/s7commctl"]
CMD ["--help"]

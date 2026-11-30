# Demo image pushed to the test registry once per version; the healthcheck fails while DEMO_HEALTH=fail.
# The unhealthy target never passes its healthcheck, whatever the stack sets, for versions that must fail.
FROM scratch AS base
ARG VERSION
COPY fakes /fakes
ENV DEMO_NAME=demo DEMO_VERSION=$VERSION
ENTRYPOINT ["/fakes", "demoapp"]

FROM base AS unhealthy
HEALTHCHECK --interval=2s --timeout=3s --start-period=1s --retries=2 CMD ["/fakes", "unhealthy"]

FROM base AS healthy
HEALTHCHECK --interval=2s --timeout=3s --start-period=1s --retries=2 CMD ["/fakes", "healthcheck"]

# Healthy for 100 seconds after its start, then unhealthy for good until its data is replaced.
FROM healthy AS late
ENV DEMO_FAIL_AFTER=100s

# Healthy, but GET /ready answers 500 for 75 seconds after the start of the app, and for good in the never target.
FROM healthy AS slow
ENV DEMO_READY_AFTER=75s

FROM healthy AS never
ENV DEMO_READY_AFTER=24h

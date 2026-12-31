# Each RUN is one script. Its line is the one of the word RUN. The options of RUN are not part of the script.
# "embedded.sh" has the rules for the names.
FROM debian:13 AS build

# <script 1>, complexity 3: && two times.
RUN apt-get update \
    # A comment between two lines of the command.
    && apt-get install --yes gzip \
    && rm -r /var/lib/apt/lists

# <script 2>, complexity 1.
RUN --mount=type=cache,target=/cache \
    make all

# <script 3>, complexity 5: &&, for, &&, if.
RUN mkdir -p /lists && for file in /in/*.txt; do gzip "$file"; done \
    && if [ -f /in/last ]; then rm /in/last; fi
# <script 4>, complexity 1. <script 5>, complexity 2: ||.
RUN echo "start"; \
    bash -c 'ls /in || true'

FROM debian:13
COPY --from=build /lists /lists
CMD ["sleep", "infinity"]

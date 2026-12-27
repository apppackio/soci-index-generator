# Verifying what runs in your account

The question this repo exists to answer: **is the code running in my AWS
account what this repository says it is?**

AppPack deploys a Lambda function into your account that has write access to
your container image repositories. The function is built from this repo. The
steps below let you check that yourself. Read the "proves / does not prove"
notes: each step answers a narrower question than it may appear to, and only
the last step connects the artifact to source.

## What you need

`aws` (with read access to your account), `gh`, `git`, `docker`, `sha256sum`,
`cmp`, `unzip`, `base64` and `od`. Step 4 builds for `linux/amd64`; on an
arm64 machine (Apple silicon, Graviton) Docker emulates, so expect it to take
minutes, not seconds.

## Step 1: ask Lambda what it is running

This is the strongest check in the procedure, because it does not trust S3.
Lambda reports `CodeSha256`, its own SHA-256 of the package it deployed.
Comparing that with the released zip's hash (step 3) verifies **what is
actually running**, whatever the bucket holds now or held when you deployed.

The CloudFormation logical ID of the function is fixed by AppPack's template:
`SociIndexGeneratorLambdaFunction`. The stack *name* is chosen by the AppPack
CLI and is not derivable from this repo, so supply your own app's stack name
(find it with `aws cloudformation list-stacks`).

```bash
aws cloudformation describe-stack-resources --stack-name <your app's stack> \
  --logical-resource-id SociIndexGeneratorLambdaFunction \
  --query 'StackResources[0].PhysicalResourceId' --output text

aws lambda get-function --function-name <that physical id> \
  --query Configuration.CodeSha256 --output text

# CodeSha256 is base64; convert to hex to compare with the release's hashes
echo '<CodeSha256 value>' | base64 -d | od -An -tx1 | tr -d ' \n'; echo
```

*Proves:* which package AWS says the function runs. Step 3 compares this
value with the released zip's hash; that comparison is what shows whether the
function runs the released zip.
*Does not prove:* anything about the source. It is a hash AWS reports about
the package it holds.

To learn which tag your account was deployed from (needed for steps 2 to 4),
read the version-pinned key, `soci-index-generator/<tag>/soci_index_generator_lambda.zip`,
from the stack template. The tag is its `vX.Y.Z` segment. (`get-function` does
not return the S3 key; it returns a presigned URL to Lambda's own copy.)

```bash
aws cloudformation get-template --stack-name <your app's stack> \
  --query TemplateBody --output json | grep -n 'soci-index-generator/'
```

Use `--output json` here: AppPack templates are JSON, and `--output text` fails
on them with `'str' object has no attribute 'items'`.

## Step 2: download what your account's Lambda was built from

```bash
mkdir verify && cd verify
aws s3 cp s3://apppack-lambdas-<region>/soci-index-generator/<tag>/soci_index_generator_lambda.zip .
sha256sum soci_index_generator_lambda.zip
```

*Proves:* what the bucket holds under that key right now.
*Does not prove:* that it is the released artifact, or that it is what your
Lambda is running (the stack could have been updated since, or the bucket
could have been written by someone else). Step 1 covers the latter.

## Step 3: compare with the public GitHub release

Each release attaches the zip and two checksum files.

```bash
gh release download <tag> --repo apppackio/soci-index-generator \
  --pattern '*.sha256' --pattern 'soci_index_generator_lambda.zip' --dir release

# the release's checksum file describes the release's zip
(cd release && sha256sum -c soci_index_generator_lambda.zip.sha256)

# the S3 copy from step 2 is byte-identical to the release zip (silent if so)
cmp soci_index_generator_lambda.zip release/soci_index_generator_lambda.zip && echo "S3 copy == release"

# what Lambda reports (step 1) is the release zip's hash: prints OK or FAILED
echo "<hex from step 1>  release/soci_index_generator_lambda.zip" | sha256sum -c -
```

*Proves:* the first command, that the release's checksum file matches the
release's zip; the second, that the bucket holds the same bytes that were
published on the release; the third, that the package your Lambda runs is the
released zip.
*Does not prove:* that those bytes were built from this source. A GitHub
release and an S3 object can both hold an artifact nobody can reproduce.
**Only step 4 ties the artifact to source.**

## Step 4: rebuild from source and compare

Run this from the `verify/` directory you created in step 2 (so that the
clone lands in `verify/soci-index-generator/`, next to `release/`).

```bash
git clone https://github.com/apppackio/soci-index-generator
cd soci-index-generator
git checkout <tag>
make build checksums
cat dist/soci_index_generator_lambda.zip.sha256 dist/bootstrap.sha256
```

Compare your rebuild with the release's files:

```bash
# the zip: ties the released zip to your rebuild (see the caveat below)
cmp dist/soci_index_generator_lambda.zip ../release/soci_index_generator_lambda.zip && echo "zip reproduces"

# the binary: your rebuild's bootstrap hash against the release's
diff dist/bootstrap.sha256 ../release/bootstrap.sha256 && echo "bootstrap reproduces"

# and bind the release's bootstrap.sha256 to the release's own zip. It names a
# file inside the zip, not a loose file, so extract it first or `sha256sum -c`
# reports "No such file"
(cd ../release && unzip -o soci_index_generator_lambda.zip bootstrap && sha256sum -c bootstrap.sha256)
```

What each does. The `diff` of `bootstrap.sha256` is the one comparison that
ties the binary to source: your build, from this tag, produced the same
binary the release shipped. The `cmp` of the zips says the same about the
framing, but see below for why it can differ legitimately. The extract-and-check
proves only that the release's `bootstrap.sha256` describes the release's own
zip; it is the release agreeing with itself, and it is needed to be sure the
`diff` above compares the binary that is actually in the zip.

## Which hash to trust: two anchors

Releases carry two hashes:

- **zip SHA-256**: exactly the bytes Lambda is given.
- **`bootstrap` SHA-256**: the compiled Go binary inside the zip, the thing
  that actually runs.

**The binary hash is the stronger signal.** The builder image is pinned by
digest, so the Go toolchain is fixed. But the `apk add` packages in that image
(`make`, `git`, `zip`, `gcc`, `musl-dev`, `zlib-dev`, `zlib-static`) are **not**
pinned. `gcc` and the static libraries are used to link the binary, so drift there
could change it too; the `zip` package only frames the archive. Concretely:

- Rebuilding soon after a release should reproduce both hashes. CI checks
  this on every push (a cached build, then a `--no-cache` build, compared) and
  the release workflow builds from the tag.
- Rebuilding **long after** a release may give a different *zip* hash with an
  **identical binary**, because the `zip` package moved. If `bootstrap`
  matches and the zip differs, the code is the same; the framing around it is
  not.
- If the **binary** differs, treat that as a real mismatch until explained.
  It may have a benign cause (an updated `gcc`, `musl-dev` or `zlib-static`
  among the unpinned packages), but a hash cannot tell a benign cause from a
  malicious one. Investigate: rebuild at the time of the release if you can,
  and ask.

**Reproducibility here is conditional, not absolute.** What CI shows is that,
at the moment it runs, a cold rebuild matches a cached build. It does not show
that the build will still reproduce next year. What a *match* proves is strong
(these bytes came from this source and this builder image); what a *mismatch*
proves is weak (something moved, possibly nothing sinister).

## What a full pass proves, and what it does not

A pass on all four steps, comparing the `bootstrap` hash, shows that the
binary inside the zip your Lambda runs reproduces from this source at that
tag, the pinned builder image, and whatever `apk` packages resolved when you
rebuilt. Those packages are not pinned, so the builder is not fully
identified by its digest.

It does **not** show:

- that the source is safe. You must read it, or trust a review of it. The
  diff against upstream is listed in `NOTICE.txt`; `source/vendor/` is
  byte-identical to upstream's.
- anything about the builder image beyond its digest, or the unpinned apk
  packages at the time of the original build.
- anything about the rest of your stack: the Lambda's IAM role, its
  environment, or the CodeBuild project that invokes it. Those are defined in
  AppPack's CloudFormation templates, not here.

## Releases are immutable by policy

Publishing writes to a version-pinned S3 key per region. The audit above is
only meaningful if a tag always means the same bytes, so:

**Published tags are never deleted and never re-pointed.** A fix ships as a
new tag.

This is a policy, not a technical guarantee, but the release workflow makes
the ordinary accidents fail. Before it uploads anything or touches S3, it asks
GitHub what state the release for the tag is in:

- **No release exists** — it creates one as a pre-release.
- **The release is still a pre-release** — this is an interrupted publish, so
  it re-uploads the assets and resumes the fan-out. A pre-release is not a
  published tag: the release page marks it incomplete, and no Lambda should be
  pointed at it.
- **The release is complete** — it refuses to run, with an error saying the tag
  has already been published and that re-publishing it would change the bytes
  under a published key. It uploads nothing and writes to no bucket.

The remaining hole is manual: a maintainer who deleted the release and
re-pushed the tag could start over from "no release exists", and the bytes
under the S3 key would change without any error. If you pinned a hash from an
earlier look at a release, a changed hash for the same tag is itself the
finding.

## What has been tested

*As of 2026-12-16.*

Steps 1 to 3 were run as written on 2026-12-16 against an AppPack sandbox
app whose Lambda runs v0.1.1. The Lambda's `CodeSha256` matched the release
zip, the S3 copy was byte-identical to the release asset, and the release's
`bootstrap.sha256` matched the binary in its zip. That run found the step 1
`get-template` command failing with `--output text`; it now uses
`--output json`.

Step 2 was also run for v0.2.0 in every region in `REGIONS.txt`: all nine S3
copies are byte-identical to the release zip.

Step 4 (rebuilding from source on a workstation) has not been run against a
release yet. The release workflow runs the same comparison (`make
repro-check`) on every tag, but that is the publisher checking itself, not
an independent rebuild. The statement that `CodeSha256` is the base64 SHA-256
of the package is AWS's documented behaviour, and the step 3 match above is
consistent with it. If one of these commands fails as written, the document
is wrong, not you.

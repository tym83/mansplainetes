#!/usr/bin/env bash
# Package the charts of a published catalog for clusters without Cozystack.
#
#   charts.sh <unpacked catalog> <version> <directory>
#
# The input is the catalog as "flux pull artifact" unpacks it, so the charts
# are the ones that Cozystack installs. The chart of the webhook is published by
# release.yaml, and the applications mansplainetes and mansplainetes-workbench
# need Cozystack.
set -euo pipefail

catalog=${1:?name the unpacked catalog}
version=${2:?say which version: vX.Y.Z}
out=${3:?name the output directory}

for chart in mansplainetes-handbook mansplainetes-lab; do
  helm package "$catalog/apps/$chart" --version "${version#v}" --destination "$out"
done

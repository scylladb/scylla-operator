# Configuring Renovate

We're using [Renovate](https://docs.renovatebot.com/) for automatic dependency updates of some components.
If you want to modify Renovate's configuration, edit the `renovate.json` file in the repository root. One rule,
which keeps Renovate from updating the modules that `go.mod` replaces, is generated from the `replace` directives.
Don't edit it by hand: run `make update-renovate-config` after changing the directives. `make verify` fails if the rule
is out of date.

You can verify your changes by running Renovate locally using the following command: `./hack/check-renovate.sh`.
It runs Renovate with `npx`, so it needs [Node.js](https://nodejs.org/). If there are any
updates that you expect Renovate to make, but the script does not report them, please adjust your configuration accordingly.

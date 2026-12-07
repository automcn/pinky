# automcn/pinky fork maintenance

This fork is the maintained downstream used by CoBeing Companion Next.
Upstream remains the main source of general fixes and new capabilities.
An upstream pull request is optional; rejection or delay does not prevent
local development or validated downstream releases.

## Branches

- `upstream/main` tracks DIYgod/pinky. Keep the fork's `main` a sync
  baseline where possible; do not rewrite its existing history.
- `dev` is the downstream integration branch. Merge upstream updates into
  it; do not reset it to upstream or force-push it.
- Use focused feature branches for new work, and keep unfinished changes
  in their existing worktrees. Keep upstream contribution branches separate.
- Use the confirmed bobolau account for remote contributions; do not push
  through other accounts without explicit permission.

## Sync and acceptance

```sh
git fetch upstream main
git switch dev
git merge --no-ff upstream/main
CGO_ENABLED=0 go build ./...
go vet ./...
go test ./...
```

Check releases/security fixes frequently; sync after reviewing the delta.
Use an isolated worktree for each update, and record the upstream SHA and
downstream acceptance evidence. Do not automatically install a build or
publish it merely because compilation passed. Test Android/iOS
compatibility, HarmonyOS, gateway approvals, and Companion Next with
appropriate real-device tests before promoting a release. Keep existing
configuration and an available rollback build.

## Distribution

Desktop update feed and the manifest's default repository point to
automcn/pinky, not DIYgod/pinky. The iPhone release kit and the extension's
download instructions also use the fork. Development builds remain
0.0.0-dev. There is no published fork update feed yet; no release, tag,
tap or signing setup is implied by this development branch.

Do not use upstream release.sh tag -push, publish, trigger or setup
against an old origin. Fork distribution needs explicit destination,
signing keys, packaging verification and authorization. Do not reuse
upstream signing credentials. Do not publish phone captures, private
test data, or secrets. Keep CoBeing-specific behavior downstream and
prefer generic reusable fixes for optional upstream contributions.

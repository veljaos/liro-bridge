# Replacing the repository for v1

Nothing here has been done on GitHub. The clean copy is made by
`python scripts/v1repo/make.py <new folder>`: one commit, by "Liro Bridge" with
GitHub's private address. It leaves out the phases, the session notes, the
decision record and the open items.

## What was checked (2026-12-30)

| Question | Answer |
|---|---|
| Will installed 0.9.x be offered v1? | **Yes, if v1 is at the same address and signed with the same release key.** The update code of 0.9.2, 0.9.3, 0.9.4 and 0.9.5 was given a made-up 1.0.0 release: each one offered it, chose the right package and checked it. Signed with another key, each one refused it. |
| And before v1 is published there? | The check gets "not found". The programs say nothing and ask again the next day. |
| What if the old repository is only renamed? | GitHub sends the old address on to it, **until a new repository takes the name**. Then the old address means the new one. |
| Old releases | They stay in the renamed repository. Their old download links stop working. Installed programs do not need them. |
| Secrets | **They do not move, and GitHub never shows them again.** Three are needed: `LIRO_RELEASE_SIGNING_KEY`, `LIRO_PACKAGE_SIGNING_KEY`, `LIRO_PACKAGE_SIGNING_PASSPHRASE`. |
| The weekly check of the Trusted List | It works in the new repository by itself, on Mondays, and mails whoever made the commit's account. In the renamed one it does not run. GitHub stops it after 60 days without a commit. |
| Pull request #1, the tags, the branches | They stay in the old one. |
| Programs that install the SDK from GitHub | One that names an old tag or commit stops installing. |
| Can the name be used again? | After a **rename**, GitHub's instructions say yes. After a **transfer**, no: GitHub retires the name for good when there were 100 clones in the week before, and there were about 440. **So: never transfer it, and never delete it.** |

Making the old one private also takes A36, a third person's data in the public
history, out of public view. Copies that others made remain.

## The steps

**(!)** marks what cannot be undone.

**Before**

1. Find your own copies of the three secrets. If one is missing, stop here.
2. Merge or close pull request #1.
3. Say that v1 may be made. Session 43 makes the clean copy again from the last commit.

**Look before anybody else can**

4. Open `C:\Users\Veljko\Desktop\liro-bridge-v1` and look through the files as a stranger would. This is the last moment before they are public.

**The old repository**

5. On GitHub, open the repository, then *Settings*.
6. Under *Repository name*, type `liro-bridge-old`, then *Rename*. (Undone by renaming it back, while the new one does not exist.)

**The new one**

7. Make a new **public** repository named `liro-bridge`. No README, no licence. It must be public: on a free account a private one has no environments, and the secrets live in those. **(!)** From now on the old address no longer leads to the old repository. If GitHub refuses the name, rename the old one back and stop: nothing is lost.
8. *Settings*, *Environments*, *New environment*: `release`.
9. In it, *Deployment branches and tags*, *Selected*, add a rule of the kind **Tag**: `v*`.
10. In it, add the secret `LIRO_RELEASE_SIGNING_KEY`.
11. Make a second environment, `package-signing`, with the same **Tag** rule.
12. In it, add `LIRO_PACKAGE_SIGNING_KEY` and `LIRO_PACKAGE_SIGNING_PASSPHRASE`.
13. `git -C C:\Users\Veljko\Desktop\liro-bridge-v1 remote add origin https://github.com/veljaos/liro-bridge.git`
14. `git -C C:\Users\Veljko\Desktop\liro-bridge-v1 push -u origin master` **(!)** What has been public may have been copied.
15. Wait until *Actions* is green.
16. In *Actions*, *Trusted List*, click *Run workflow* once, and wait until it is green.

**A rehearsal, which no installed program is offered**

17. `git -C C:\Users\Veljko\Desktop\liro-bridge-v1 tag -a v1.0.0-rc4 -m "Liro Bridge 1.0.0-rc4"`
18. `git -C C:\Users\Veljko\Desktop\liro-bridge-v1 push origin v1.0.0-rc4`
19. Wait for the release workflow. It proves the three secrets. The release must say *Pre-release*.

**v1**

20. `git -C C:\Users\Veljko\Desktop\liro-bridge-v1 tag -a v1.0.0 -m "Liro Bridge 1.0.0"`
21. `git -C C:\Users\Veljko\Desktop\liro-bridge-v1 push origin v1.0.0` **(!)** Within a day every installed 0.9.x offers v1. A mistake can only be repaired by a newer version.

**Last**

22. Open `liro-bridge-old`, *Settings*, *Change visibility*, *Make private*. The old history, and A36 with it, is then out of public view. (Can be undone.)

## If something goes wrong

- Before step 7: rename the old one back.
- After step 7, before step 21: rename the new one to something else, then the old one back. Installed programs are as before.
- After step 21: publish v1.0.1.

## The other way, not advised

Replacing the contents of the same repository with one commit keeps the
secrets and the old links. But the old commits stay reachable through the tags,
the releases and pull request #1, so the history would not be gone.

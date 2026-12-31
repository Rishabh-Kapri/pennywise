# Android lab

Android 14 on a Fly Machine, to run and look at the app without an emulator on your own computer.
It has no public address, holds only made-up data, and stops itself after 30 minutes without use.

## Use

```bash
ops/android-lab/lab up              # start it
ops/android-lab/lab app             # build this checkout's android-frontend there and open it,
                                    # signed in to the demo budget, with sample jobs
ops/android-lab/lab app plain       # the same without either
ops/android-lab/lab shot a.png      # screenshot
ops/android-lab/lab tap "Activity"  # tap by text; tap '?' lists what's on screen
ops/android-lab/lab record a.mp4 15 # 15 seconds of video
ops/android-lab/lab frames          # how smooth it was since the last time you asked
ops/android-lab/lab log             # errors from the app
ops/android-lab/lab adb shell input tap 540 900
ops/android-lab/lab api my-branch   # rebuild the demo API from a pushed branch (default dev)
ops/android-lab/lab down            # stop it now
```

## Setting up

- `lab deploy` builds the image on Fly and updates the machine.
- `lab apk <file>`: a preview APK (`eas build:download`) for its native code. Needed again only when the app's native code changes, that is when its `version` goes up.

## How it works

- Fly has no nested virtualization, so Google's emulator can't run. [redroid](https://github.com/remote-android/redroid-doc) runs Android as a container instead, on the machine's own kernel.
- Android needs the kernel's binder driver, and Fly's kernel is built without it. `binder.sh` builds it from the same version of the public kernel source and loads it. `shim.py` looks up the ten functions it needs that the kernel doesn't offer to modules. This has to be a Machine: a Sprite isn't allowed to load modules.
- When Fly updates its kernel, the next `lab up` builds binder again, which takes a minute. If that fails, `fly logs -a pennywise-android-lab --no-tail` says why; a new kernel series may need a change in `shim.py`.
- `/data` is a volume and survives stops. Everything else is in the image.

## Cost and time

- $0.18 an hour while it runs, and about $3 a month for the disk (Fly's prices in December 2026).
- Starting takes about 30 seconds, `lab app` 45, `lab api` 3 minutes.

## Limits

- The CPU draws the screen, at up to 30 frames a second. Judge how an animation looks here, not whether a phone runs it at 60.
- No Google Play services: no push, no Google sign-in.
- It isn't a phone. Check cameras, SMS and widgets on a real one.

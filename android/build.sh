set -e
: "${KEYPASS:?Set KEYPASS to the password of your signing key}"
cd "$(dirname "$0")"; J=/usr/lib/android-sdk/platforms/android-23/android.jar; rm -rf out; mkdir -p out/cls
aapt package -f -m -J out -M AndroidManifest.xml -S res -A assets -I $J -F out/u.apk
javac -nowarn -source 8 -target 8 -bootclasspath $J -d out/cls src/app/thunder/deck/*.java out/app/thunder/deck/R.java
dalvik-exchange --dex --min-sdk-version=24 --output=out/classes.dex out/cls
(cd out && aapt add u.apk classes.dex >/dev/null)
zipalign -f 4 out/u.apk out/a.apk
[ -f ../key.jks ] || keytool -genkeypair -keystore ../key.jks -storepass "$KEYPASS" -keypass "$KEYPASS" -alias t -keyalg RSA -keysize 2048 -validity 10000 -dname CN=Thunder
apksigner sign --ks ../key.jks --ks-pass pass:"$KEYPASS" --out ../Thunder.apk out/a.apk
apksigner verify --verbose --min-sdk-version 24 ../Thunder.apk

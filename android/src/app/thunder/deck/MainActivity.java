package app.thunder.deck;

import android.Manifest;
import android.app.Activity;
import android.app.ActivityManager;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.media.AudioManager;
import android.net.wifi.WifiManager;
import android.os.Bundle;
import android.os.Vibrator;
import android.speech.RecognitionListener;
import android.speech.RecognizerIntent;
import android.speech.SpeechRecognizer;
import android.speech.tts.TextToSpeech;
import android.view.View;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.WebChromeClient;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.InetAddress;
import java.net.InterfaceAddress;
import java.net.NetworkInterface;
import java.net.SocketTimeoutException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.atomic.AtomicBoolean;
import org.json.JSONObject;

public class MainActivity extends Activity implements RecognitionListener {
    private static final String PAGE = "file:///android_asset/index.html";
    private WebView web;
    private TextToSpeech tts;
    private volatile boolean ttsReady;
    private SpeechRecognizer ears;
    private final AtomicBoolean finding = new AtomicBoolean();

    @Override
    protected void onCreate(Bundle b) {
        super.onCreate(b);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        setVolumeControlStream(AudioManager.STREAM_MUSIC);
        web = new WebView(this);
        web.setBackgroundColor(Color.rgb(29, 8, 48));
        web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setTextZoom(100);
        s.setAllowContentAccess(false);
        web.setWebChromeClient(new WebChromeClient());
        web.setWebViewClient(new WebViewClient() { // only the app's own page is ever shown
            @Override public boolean shouldOverrideUrlLoading(WebView v, String url) { return true; }
        });
        web.addJavascriptInterface(new Bridge(), "TB");
        setContentView(web);
        web.loadUrl(PAGE);
        tts = new TextToSpeech(getApplicationContext(), new TextToSpeech.OnInitListener() {
            @Override public void onInit(int st) {
                if (st == TextToSpeech.SUCCESS) { tts.setLanguage(Locale.UK); ttsReady = true; }
            }
        });
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[] {Manifest.permission.RECORD_AUDIO}, 1);
    }

    private void full() {
        web.setSystemUiVisibility(View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
            | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY);
    }

    @Override public void onWindowFocusChanged(boolean f) { super.onWindowFocusChanged(f); if (f) full(); }
    @Override public void onBackPressed() { full(); } // Back does nothing: leave with "Hold: exit"
    @Override protected void onDestroy() {
        if (ears != null) ears.destroy();
        if (tts != null) tts.shutdown();
        web.destroy();
        super.onDestroy();
    }

    private void js(final String code) {
        runOnUiThread(new Runnable() { @Override public void run() { if (!isDestroyed()) web.evaluateJavascript(code, null); } });
    }
    private boolean pinned() {
        return ((ActivityManager) getSystemService(Context.ACTIVITY_SERVICE)).getLockTaskModeState() != ActivityManager.LOCK_TASK_MODE_NONE;
    }

    private class Bridge {
        @JavascriptInterface public void pin() {
            runOnUiThread(new Runnable() { @Override public void run() {
                try { if (!pinned()) startLockTask(); } catch (RuntimeException e) { /* pinning is switched off on this tab */ }
                full();
            } });
        }
        @JavascriptInterface public void exit() {
            runOnUiThread(new Runnable() { @Override public void run() {
                try { if (pinned()) stopLockTask(); } catch (RuntimeException e) { /* was not pinned by us */ }
                finishAndRemoveTask();
            } });
        }
        @JavascriptInterface public void buzz() { Vibrator v = (Vibrator) getSystemService(VIBRATOR_SERVICE); if (v != null) v.vibrate(18); }
        @JavascriptInterface public void speak(String t) { if (ttsReady) tts.speak(t, TextToSpeech.QUEUE_FLUSH, null, "t"); }
        @JavascriptInterface public void dim(final boolean on) {
            runOnUiThread(new Runnable() { @Override public void run() {
                WindowManager.LayoutParams p = getWindow().getAttributes();
                p.screenBrightness = on ? 0.02f : WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE;
                getWindow().setAttributes(p);
            } });
        }
        @JavascriptInterface public void listen() { runOnUiThread(new Runnable() { @Override public void run() { startEars(); } }); }
        @JavascriptInterface public void quiet() { runOnUiThread(new Runnable() { @Override public void run() { if (ears != null) ears.cancel(); } }); }
        @JavascriptInterface public void find() { if (finding.compareAndSet(false, true)) new Thread(new Runnable() { @Override public void run() { try { look(); } finally { finding.set(false); } } }).start(); }
    }

    // Asks every device on this Wi-Fi "are you Thunder?" and reports who answers.
    private void look() {
        WifiManager w = (WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE);
        WifiManager.MulticastLock lock = w == null ? null : w.createMulticastLock("thunder");
        try (DatagramSocket s = new DatagramSocket()) {
            if (lock != null) lock.acquire();
            s.setBroadcast(true);
            s.setSoTimeout(1200);
            byte[] q = "THUNDER?".getBytes("US-ASCII");
            List<InetAddress> to = new ArrayList<InetAddress>();
            to.add(InetAddress.getByName("255.255.255.255"));
            for (NetworkInterface n : Collections.list(NetworkInterface.getNetworkInterfaces()))
                if (n.isUp() && !n.isLoopback())
                    for (InterfaceAddress a : n.getInterfaceAddresses())
                        if (a.getBroadcast() != null) to.add(a.getBroadcast());
            for (InetAddress a : to) try { s.send(new DatagramPacket(q, q.length, a, 47655)); } catch (java.io.IOException e) { /* that network is not usable */ }
            byte[] buf = new byte[64];
            for (int i = 0; i < 4; i++) {
                DatagramPacket p = new DatagramPacket(buf, buf.length);
                s.receive(p);
                if (new String(buf, 0, p.getLength(), "US-ASCII").startsWith("THUNDER!"))
                    js("window.found&&found(" + JSONObject.quote(p.getAddress().getHostAddress()) + ")");
            }
        } catch (SocketTimeoutException e) { // nobody (else) answered
        } catch (Exception e) { // no Wi-Fi
        } finally { if (lock != null && lock.isHeld()) lock.release(); }
    }

    // ---- voice
    private void startEars() {
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[] {Manifest.permission.RECORD_AUDIO}, 1);
            err("Allow the microphone, then try again");
            return;
        }
        if (!SpeechRecognizer.isRecognitionAvailable(this)) { err("Install or update the Google app for voice"); return; }
        if (tts != null) tts.stop();
        if (ears != null) ears.destroy();
        ears = SpeechRecognizer.createSpeechRecognizer(this);
        ears.setRecognitionListener(this);
        Intent i = new Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH);
        i.putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM);
        i.putExtra(RecognizerIntent.EXTRA_LANGUAGE, "en-IN");
        i.putExtra(RecognizerIntent.EXTRA_PARTIAL_RESULTS, true);
        i.putExtra(RecognizerIntent.EXTRA_CALLING_PACKAGE, getPackageName());
        ears.startListening(i);
    }
    private void err(String m) { js("window.heardErr&&heardErr(" + JSONObject.quote(m) + ")"); }
    private void heard(Bundle b, boolean end) {
        ArrayList<String> l = b == null ? null : b.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION);
        if (l != null && !l.isEmpty() && l.get(0).length() > 0) js("window.heard&&heard(" + JSONObject.quote(l.get(0)) + "," + end + ")");
        else if (end) err("I didn't catch that");
    }
    @Override public void onResults(Bundle b) { heard(b, true); }
    @Override public void onPartialResults(Bundle b) { heard(b, false); }
    @Override public void onError(int e) {
        if (e == SpeechRecognizer.ERROR_NETWORK || e == SpeechRecognizer.ERROR_NETWORK_TIMEOUT) err("Voice needs the internet");
        else if (e == SpeechRecognizer.ERROR_INSUFFICIENT_PERMISSIONS) err("Allow the microphone for Thunder and Google");
        else err("I didn't catch that");
    }
    @Override public void onReadyForSpeech(Bundle b) {}
    @Override public void onBeginningOfSpeech() {}
    @Override public void onRmsChanged(float v) {}
    @Override public void onBufferReceived(byte[] b) {}
    @Override public void onEndOfSpeech() {}
    @Override public void onEvent(int t, Bundle b) {}
}

package com.whatsmcp.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;
import android.util.Log;
import java.io.File;
import java.io.IOException;

/** Keeps the whatsMCP program running. The permanent notification is what stops Android from ending it. */
public class ServerService extends Service {
    private Process server;
    private PowerManager.WakeLock awake;

    static ProcessBuilder program(Context context, String... command) {
        ProcessBuilder builder = new ProcessBuilder(command);
        builder.environment().put("HOME", context.getFilesDir().getPath());
        builder.environment().put("TMPDIR", context.getCacheDir().getPath());
        return builder;
    }

    static String path(Context context) {
        return context.getApplicationInfo().nativeLibraryDir + "/libwhatsmcp.so";
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        getSystemService(NotificationManager.class).createNotificationChannel(
            new NotificationChannel("server", "Server", NotificationManager.IMPORTANCE_LOW));
        Notification notification = new Notification.Builder(this, "server")
            .setSmallIcon(R.drawable.status)
            .setContentTitle("whatsMCP is running")
            .setContentIntent(PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE))
            .build();
        if (Build.VERSION.SDK_INT >= 34) startForeground(1, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        else startForeground(1, notification);
        if (awake == null) {
            // Without it the phone sleeps with the screen off and AI apps get no answer.
            awake = getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "whatsmcp:server");
            awake.acquire();
            new Thread(this::run).start();
        }
        return START_STICKY;
    }

    private void run() {
        File nowhere = new File("/dev/null"); // the program writes its own log file
        try {
            // Android can end this app without ending the program it had started.
            program(this, "pkill", "-f", path(this)).start().waitFor();
            synchronized (this) {
                server = program(this, path(this), "--background").redirectErrorStream(true).redirectOutput(nowhere).start();
            }
            Log.i("whatsMCP", "server ended with " + server.waitFor());
        } catch (IOException | InterruptedException e) {
            Log.e("whatsMCP", "server not started", e);
        }
        stopSelf(); // the program restarts itself after a crash, so it only ends when the owner quits
    }

    @Override
    public void onDestroy() {
        synchronized (this) {
            if (server != null) server.destroy();
        }
        awake.release();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}

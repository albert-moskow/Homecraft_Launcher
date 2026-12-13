// homecraft-rt: поднимает встроенную JVM (Invocation API) и вызывает main класс игры.
// Работает, когда files/jre/lib/arm64/libjvm.so существует (Этап 1: OpenJDK/Temurin).
// Если JVM нет — возвращает понятный код ошибки, никакого молчаливого падения.
#include <jni.h>
#include <dlfcn.h>
#include <string>
#include <vector>
#include <android/log.h>

#define LOG_TAG "homecraft-rt"
#define LOGI(...) __android_log_print(ANDROID_LOG_INFO, LOG_TAG, __VA_ARGS__)
#define LOGE(...) __android_log_print(ANDROID_LOG_ERROR, LOG_TAG, __VA_ARGS__)

typedef jint (*CreateJVMFn)(JavaVM **, JNIEnv **, void *);

extern "C" JNIEXPORT jint JNICALL
Java_ru_p7z_homecraft_launcher_GameRuntime_startGame(
        JNIEnv *env, jclass /*clazz*/,
        jstring javaHome, jstring classpath, jstring mainClass,
        jobjectArray args, jstring gameDir) {

    const char *home = env->GetStringUTFChars(javaHome, nullptr);
    const char *cp = env->GetStringUTFChars(classpath, nullptr);
    const char *main = env->GetStringUTFChars(mainClass, nullptr);
    const char *dir = env->GetStringUTFChars(gameDir, nullptr);

    LOGI("Запуск: main=%s, gameDir=%s", main, dir);

    // 1. libjvm.so из встроенного JRE
    std::string jvmPath = std::string(home) + "/lib/arm64/libjvm.so";
    void *handle = dlopen(jvmPath.c_str(), RTLD_NOW);
    if (!handle) {
        // типовые раскладки других сборок JRE
        jvmPath = std::string(home) + "/lib/server/libjvm.so";
        handle = dlopen(jvmPath.c_str(), RTLD_NOW);
    }
    if (!handle) {
        LOGE("BLOCKED: %s не найден: %s", home, dlerror());
        env->ThrowNew(env->FindClass("java/lang/IllegalStateException"),
                      ("Не удалось загрузить libjvm.so из " + std::string(home) +
                       ". Соберите Java-ядро (native/openjdk/build.sh) или укажите jreDownloadUrl.").c_str());
        return -1;
    }

    auto create = (CreateJVMFn) dlsym(handle, "JNI_CreateJavaVM");
    if (!create) {
        LOGE("JNI_CreateJavaVM не найден в libjvm.so");
        return -2;
    }

    // 2. Опции JVM: classpath, рабочая память из конфига приходит через -Xmx в args JVM? —
    //    память задаётся на Kotlin стороне через отдельную опцию; здесь минимум.
    JavaVMOption options[3];
    std::string cpOpt = "-Djava.class.path=" + std::string(cp);
    std::string cwdOpt = "-Duser.dir=" + std::string(dir);
    std::string homeOpt = "-Djava.home=" + std::string(home);
    options[0].optionString = cpOpt.data();
    options[1].optionString = cwdOpt.data();
    options[2].optionString = homeOpt.data();

    JavaVMInitArgs vmArgs;
    // В NDK определён максимум JNI_VERSION_1_6; JDK 21 принимает его как минимум Invocation API.
    vmArgs.version = JNI_VERSION_1_6;
    vmArgs.nOptions = 3;
    vmArgs.options = options;
    vmArgs.ignoreUnrecognized = JNI_FALSE;

    JavaVM *jvm = nullptr;
    JNIEnv *jenv = nullptr;
    jint rc = create(&jvm, &jenv, &vmArgs);
    if (rc != JNI_OK) {
        LOGE("JNI_CreateJavaVM: код %d", rc);
        return -3;
    }
    LOGI("JVM поднята");

    // 3. main(String[] args)
    jclass cls = jenv->FindClass(main);
    if (!cls) {
        LOGE("Класс %s не найден (classpath неверен?)", main);
        jenv->ExceptionClear();
        return -4;
    }
    jmethodID mid = jenv->GetStaticMethodID(cls, "main", "([Ljava/lang/String;)V");
    if (!mid) {
        LOGE("main(String[]) не найден в %s", main);
        jenv->ExceptionClear();
        return -5;
    }
    jenv->CallStaticVoidMethod(cls, mid, args);

    if (jenv->ExceptionCheck()) {
        jenv->ExceptionDescribe();
        jenv->ExceptionClear();
    }
    // 4. Дождаться выхода не-daemon потоков и уничтожить JVM
    jint exitCode = 0;
    if (jvm->DetachCurrentThread() == JNI_OK) {
        // DestroyJavaVM ждёт завершения всех живых потоков (в т.ч. игровых)
        exitCode = jvm->DestroyJavaVM() == JNI_OK ? 0 : -6;
    }
    LOGI("Игра завершилась, код %d", exitCode);
    return exitCode;
}

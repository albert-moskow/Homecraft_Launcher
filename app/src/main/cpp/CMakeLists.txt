cmake_minimum_required(VERSION 3.22.1)
project(homecraft-rt CXX)

add_library(homecraft-rt SHARED homecraft-rt.cpp)

find_library(log-lib log)
find_library(dl-lib dl)
target_link_libraries(homecraft-rt
        ${log-lib}
        ${CMAKE_ANDROID_STL_TYPE}
        android)
# dlopen/dlsym из libdl уже в bionic; -ldl для совместимости
target_link_libraries(homecraft-rt dl)

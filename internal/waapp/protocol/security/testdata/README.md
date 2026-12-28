# MEX 响应夹具

夹具使用合成值，按 2026-12-28 核验的 Android 个人版 `2.27.1.71`、商业版 `2.26.49.78` 和 iOS 两版 `26.49.75` 所附原生 schema 编码。Android 的操作 ID 取自 `assets/whatsapp-android-mex_client_persist_ids.json`，响应布局取自 `assets/whatsapp-android-mex_argo_wire_types.argo`；iOS 对应应用资源根目录中的 `whatsapp-ios-mex_client-persist.json`、`whatsapp-ios-mex_argo_wire_types.argo`。通过 `argo-go/wirecodec` 解析原生类型并编码合成响应，生产解码器使用服务内 GraphQL 定义生成的类型。

`native_mex_responses.json` 覆盖两个平台共用的 `GetTwofaQuery`、`HasPasswordQuery`、`WWWGetCertificates`，包含 `__typename`、可空 `strong_id__`、列表中的空元素及浮点字段。`android_mex_responses.json` 和 `ios_mex_responses.json` 各覆盖剩余 5 个操作；iOS 额外覆盖二进制 `encrypted_fbid`、可空恢复字段及 `lid`。操作解析和 IQ 交换分别验证相应平台的 document ID 与解码结果。所有值均为测试占位值。

| 平台 / 原生资产 | 个人版 SHA-256 | 商业版 SHA-256 |
| --- | --- | --- |
| Android Persisted IDs | `dae72137cf22be0a7a09cab9f0b3bf5da65ae7c8cf4513cdd165703b60df540f` | `e070f269fbe838138e4f15ed4b6fe5531c254eeba5b468ce79ae696f288eb64c` |
| Android Argo wire types | `4ef54c2d84ad2947573a14cc847fd629b1e658bab645b0602a19f7f3beeec24c` | `00330d7fd5f4dcb313739eec21663c925a26fe43227b0ead6f02fb34a8372378` |
| iOS Persisted IDs | `76d7db4c918c3ba72a55ecb0c399547637928a79adb67ba92866c40b84a19cd7` | `f64fc0e33c77154b5a203f3e6c45fd770f5a04b3590127e09449dcee7972c003` |
| iOS Argo wire types | `240750effec10a0deda2e5241b4dcfd8560a7871b947234dfdf9ecce45e9be29` | `1b6b92fce072ea2aeaff77129534e9539ca0c4758219d4a24025d1713e6e6bfb` |

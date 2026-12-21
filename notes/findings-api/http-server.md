# 文档说明

![image-20261220230002702](assets/image-20261220230002702.png)

>1. 定义一个函数去接收`http.ReponseWriter`还有`http.Request`去作为一个handler类型的函数
>2. Fprintf会向`w`输出该字符串

![image-20261220230208186](assets/image-20261220230208186.png)

> 打印请求头的函数
>
> 1. 第一个循环是遍历获取请求头,`req`底层是一个map数组,先要根据请求头获得name:请求头名称
> 2. 第二个循环是获取请求头的值,一个req允许有多个同名的请求头,放到map里面时,他们会变成一个[]string,用for去遍历输出到w

![image-20261220230539969](assets/image-20261220230539969.png)

> 1. 用`HandlerFunc`去注册一个handlers,然后设置默认的路由规则,第一个参数就是`路由规则`
> 2. 用`ListenAndServe`设置监听端口还有`路由规则`
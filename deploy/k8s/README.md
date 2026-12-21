# Kubernetes local deployment

Build the two images with Docker, then load them into kind (`kind load docker-image limitlab-backend:dev limitlab-web:dev`) or the selected local cluster. Create the Redis Secret before applying the manifests:

```sh
kubectl apply -f deploy/k8s/namespace.yaml
kubectl -n limitlab create secret generic redis-auth --from-literal=password='replace-with-a-local-secret'
kubectl apply -f deploy/k8s/
kubectl -n limitlab rollout status deployment/redis
kubectl -n limitlab rollout status deployment/backend
kubectl -n limitlab rollout status deployment/web
kubectl -n limitlab port-forward service/web 8088:8080
```

The backend uses three replicas and Redis shared state. Demo configuration and failure injection are disabled. The web app is available at `http://127.0.0.1:8088`. On 2026-12-20, a kind cluster using `kindest/node:v1.33.1` successfully rolled out Redis, web, and three backend pods. Thirty requests for one client yielded 10 accepted and 20 rejected across the pods. A backend pod replacement preserved its Redis quota. The temporary cluster was deleted afterward. HPA configuration applied, but CPU-based scaling was not validated because metrics-server was absent from the cluster.
